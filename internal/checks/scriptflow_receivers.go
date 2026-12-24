package checks

import (
	"regexp"
	"strings"
)

// Who gets what a call sends: the network, something on this computer, or something nobody can
// tell from the script alone.

var (
	calledName = regexp.MustCompile(`([\w$]+)\s*\(?\s*$`)
	// netNames are the names flowClasses gives to connections.
	netNames = regexp.MustCompile(`(?:^|[^\w])(?:(?:socket|net|WebSocket|XMLHttpRequest|http\.client|smtplib|ftplib)\.conn|https\.req)$`)
	// alwaysNet are calls that reach the network whatever stands before them.
	alwaysNet = regexp.MustCompile(`::|\bcurl_|\bnavigator\.|\bdns\.|\b\w*[rR]esolver?\.|\bURI\b|\bgethostbyname|\bgetaddrinfo|\bmail\s*\(`)
	// sendsAlways are the methods that are made to send. The others (write, end, get, print) belong
	// to anything, and say nothing when nobody knows what they are called on.
	sendsAlways = wordsIn(`post patch send sendall sendto sendBeacon sendMail sendmail send_message send_text send_bytes storbinary storlines upload_file upload_fileobj
		put_object putObject send_photo send_document uploadString uploadFile uploadData uploadValues UploadString UploadFile UploadData UploadValues
		request fetch Post PostForm axios got needle`)
	// takesAddress are the methods whose first argument is an address.
	takesAddress = wordsIn(`get put delete head stream Get NewRequest urlopen urlretrieve fopen file_get_contents Request`)
	isTest       = regexp.MustCompile(`(?:^|[^\w.])(?:describe|it|test)\s*\(|\bexpect\s*\(|\bassert\b`)
)

// receiver tells who gets what a call sends. at is where the call starts, open the place after its
// opening bracket.
func (f *flow) receiver(st *statement, at, open int) (n nature, method string) {
	call := st.code[at:open]
	m := calledName.FindStringSubmatchIndex(call)
	if m == nil {
		return nature{thing: isNetwork}, ""
	}
	method = call[m[2]:m[3]]
	switch method {
	case "fwrite", "fputs":
		args := argRanges(st.code, open, len(st.code))
		return f.whatIs(st, args[0][0], args[0][1]), "write"
	case "fopen", "file_get_contents":
		return nature{}, method
	}
	if alwaysNet.MatchString(call) || f.lang == langPowerShell {
		return nature{thing: isNetwork}, method
	}
	name := at + m[2]
	dot := name
	for dot > 0 && st.code[dot-1] == ' ' {
		dot--
	}
	if dot == 0 || st.code[dot-1] != '.' {
		if _, own := f.funcs[method]; own {
			return nature{thing: noNetwork}, method // followed as a function of the script
		}
		n, found := f.bindings().resolve(method, st, f.at, 0)
		if !found && netRoots[method] {
			n.thing = isNetwork
		}
		return n, method
	}
	from := calledOn(st.code, dot-1)
	n = f.whatIs(st, from, dot-1)
	if n.thing == nobodyKnows {
		if _, own := f.funcs[method]; own {
			// A client of the script's own: what its method does tells what it is.
			n.thing = f.ownClient(method)
		}
	}
	return n, method
}

// calledOn returns where the expression that ends at a dot starts.
func calledOn(code string, dot int) int {
	i := dot
	for i > 0 {
		k := i
		for k > 0 && (code[k-1] == ' ' || code[k-1] == '?' || code[k-1] == '!') {
			k--
		}
		if k > 0 && (code[k-1] == ')' || code[k-1] == ']') {
			depth := 0
			for k > 0 {
				k--
				if c := code[k]; c == ')' || c == ']' || c == '}' {
					depth++
				} else if c == '(' || c == '[' || c == '{' {
					if depth--; depth == 0 {
						break
					}
				}
			}
			i = k
			if k == 0 || !isNameByte(code[k-1]) && code[k-1] != ')' && code[k-1] != ']' {
				return i
			}
			continue
		}
		for k > 0 && (isNameByte(code[k-1]) || code[k-1] == '$') {
			k--
		}
		if k == i {
			return i
		}
		i = k
		if i == 0 || code[i-1] != '.' {
			return i
		}
		i--
	}
	return i
}

// whatIs tells what a part of a statement is.
func (f *flow) whatIs(st *statement, from, to int) nature {
	if to <= from {
		return nature{}
	}
	if netNames.MatchString(st.code[from:to]) {
		return nature{thing: isNetwork}
	}
	return f.bindings().kindOf(binding{code: st.code[from:to], text: st.text[from:to]}, st, f.at, 0)
}

func (f *flow) bindings() *binder {
	if f.binder == nil {
		f.binder = newBinder(f.script, nil, f.funcs)
	}
	return f.binder
}

// ownClient looks into a method of the script: one that sends makes its object a client.
func (f *flow) ownClient(method string) thing {
	if kind, known := f.clients[method]; known {
		return kind
	}
	if f.clients == nil {
		f.clients = map[string]thing{}
	}
	f.clients[method] = noNetwork
	at := f.at
	defer func() { f.at = at }()
	scope := f.funcs[method]
	for i := range f.stmts {
		st := &f.stmts[i]
		if st.scope != scope || st.words&wordNet == 0 {
			continue
		}
		f.at = i
		for _, loc := range netCall.FindAllStringIndex(st.code, 4) {
			if n, _ := f.receiver(st, loc[0], loc[1]); n.thing == isNetwork {
				f.clients[method] = isNetwork
				return isNetwork
			}
		}
	}
	return noNetwork
}

// inTest reports code of a test, and a script that replaces the network by a double.
func (f *flow) inTest(st *statement) (test, mocked bool) {
	if f.test == 0 {
		f.test = 1
		for i := range f.stmts {
			s := &f.stmts[i]
			if s.doc || len(s.text) > maxRuleLine {
				continue
			}
			if hasAny(s.code, "describe", "it(", "test", "expect", "assert") && isTest.MatchString(s.code) {
				f.test |= 2
			}
			if hasAny(s.text, "ock", "respon", "respx", "httpretty", "setupServer", "patch", "setattr") && mocksNetwork.MatchString(s.text) {
				f.test |= 4
			}
		}
	}
	test = f.lang == langJS && f.test&2 != 0
	for scope := st.scope; scope > 0; scope = f.scopes[scope].parent {
		test = test || strings.HasPrefix(strings.ToLower(f.scopes[scope].name), "test")
	}
	return test, f.test&4 != 0
}

// surely tells whether a call sends to the network: for certain, or perhaps. where is the text of
// its arguments with the addresses its names hold.
func (f *flow) surely(st *statement, at, open int, where string) (sends, unsure bool) {
	n, method := f.receiver(st, at, open)
	test, mocked := f.inTest(st)
	switch n.thing {
	case noNetwork:
		return false, false
	case isNetwork:
		return true, mocked
	}
	outside := len(hostsIn(where)) > 0
	switch {
	case sendsAlways[method]:
		return true, !outside || test || mocked
	case takesAddress[method]:
		return outside, test || mocked
	}
	return false, false
}
