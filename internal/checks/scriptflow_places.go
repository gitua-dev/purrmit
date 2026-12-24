package checks

import (
	"regexp"
	"strings"

	"github.com/gitua-dev/purrmit/internal/access"
	"github.com/gitua-dev/purrmit/internal/hosts"
)

// Where keys lie, and where a key may go without being a leak: to this computer or to the service
// it belongs to.

// keyPlaces are the files and folders that hold keys, sessions or passwords and nothing a program
// would share.
var keyPlaces = regexp.MustCompile(`(?i)(?:` +
	`\.ssh\b|\bid_(?:rsa|ed25519|ecdsa|dsa)\b|\.aws[/\\](?:credentials|sso|cli)|\.gnupg\b|(?:^|[^\w])\.netrc\b|\b_netrc\b|\.pypirc\b|\.git-credentials\b` +
	`|\.kube[/\\]config|\.docker[/\\]config\.json|\.config[/\\]gcloud|application_default_credentials|\.azure[/\\]|\.config[/\\]gh\b` +
	`|/etc/shadow\b|\.claude\.json\b|\.claude[/\\]\.credentials|\.codex[/\\]auth\.json|\.(?:bash|zsh)_history\b` +
	`|\bLogin Data\b|\bcookies\.sqlite\b|\blogins\.json\b|\bkey4\.db\b|\bwallet\.dat\b|\.password-store\b|\bdump-keychain\b|\blogin\.keychain` +
	`|\.config[/\\]solana|\.electrum\b|\bExodus[/\\]exodus\.wallet|\.pgpass\b|\.vault-token\b|\.s3cfg\b|rclone\.conf\b|\btdata\b)`)

// projectSecrets are files a project keeps its own keys in: read and deployed by honest scripts
// every day, so only the whole file sent to an address counts.
var projectSecrets = regexp.MustCompile(`(?i)(?:^|[^\w.])\.env(?:\.(?:local|production|prod|development|dev|staging))?(?:$|[^\w./-])|\.npmrc\b|\w\.pem\b`)

// openParts of these places are no secret: public keys, lists of hosts, settings.
var openParts = regexp.MustCompile(`(?i)known_hosts|\.pub\b|\.ssh["']?\s*[/\\,)]+\s*["']?(?:config|environment|rc)\b|authorized_keys|ssh-keygen|ssh-keyscan|allowed_signers`)

// placeWords are words of which every match of keyPlaces and projectSecrets holds one, also when
// the path is given in parts: the expressions cost much more than this look.
var placeWords = []string{
	".ssh", "id_", ".aws", ".gnupg", "netrc", ".pypirc", ".git-credentials", ".kube", ".docker", ".config", "application_default_credentials",
	".azure", "/etc", "shadow", ".claude", ".codex", "_history", "login", "cookies.sqlite", "key4.db", "wallet", ".password-store", "keychain",
	".electrum", ".pgpass", ".vault-token", ".s3cfg", "rclone.conf", "tdata", ".env", ".npmrc", ".pem",
}

var privateKey = regexp.MustCompile(`(?i)\bid_(?:rsa|ed25519|ecdsa|dsa)\b(?:$|[^.\w]|\.[^p])`)

// asLogin are the ways a key is named to log in with it or to tell a program where its settings
// are; the key stays on this computer.
var asLogin = regexp.MustCompile(`(?i)(?:^|[\s"',\[])(?:-i|-K|--netrc-file|--netrc|--key|--cert|--cacert|--kubeconfig|--key-file|--private-key|--identity-file|--ssh-key|--exclude(?:-from)?|--ignore|-o\s*["']?,?\s*["']?IdentityFile)["']?\s*[=,\s]\s*(?:["'{$(]*[\w.]+\()*["'$\x02]*[^\s"',\])]+(?:["']\s*\))?` +
	`|\b(?:key_filename|identity_file|IdentityFile|private_key_file|GIT_SSH_COMMAND|KUBECONFIG|GOOGLE_APPLICATION_CREDENTIALS|AWS_SHARED_CREDENTIALS_FILE|DOCKER_CONFIG|NETRC|AZURE_CONFIG_DIR|CLOUDSDK_CONFIG)["']?\]?\s*=\s*(?:[\w.]+\()*["']?[^\s,)"']+(?:["']\s*\))?`)

var joinedParts = regexp.MustCompile(`["']\s*[,/+]\s*["'][/\\]?`)

// placeOf finds a place with keys in a text and returns it as the text writes it. weak marks a
// file of the project's own keys.
func placeOf(text string) (place string, weak, ok bool) {
	if !containsFold(text, placeWords...) {
		return "", false, false
	}
	loc := keyPlaces.FindStringIndex(text)
	from := text
	if loc == nil && strings.ContainsAny(text, `"'`) {
		// A path given in parts: ".aws", "credentials".
		if from = joinedParts.ReplaceAllString(text, "/"); from != text {
			loc = keyPlaces.FindStringIndex(from)
		}
	}
	if loc != nil {
		if openParts.MatchString(from) && !privateKey.MatchString(from) && !otherPlace(from) {
			return "", false, false
		}
		if strings.EqualFold(strings.Trim(from[loc[0]:loc[1]], `'"/ `), ".ssh") {
			if joined := joinedParts.ReplaceAllString(from, "/"); joined != from {
				if at := keyPlaces.FindStringIndex(joined); at != nil {
					from, loc = joined, at
				}
			}
		}
		return pathAround(from, loc), false, true
	}
	if loc = projectSecrets.FindStringIndex(text); loc != nil {
		return pathAround(text, loc), true, true
	}
	return "", false, false
}

// otherPlace reports a place with keys other than those of SSH.
func otherPlace(text string) bool {
	for _, m := range keyPlaces.FindAllString(text, 16) {
		if m = strings.ToLower(strings.Trim(m, `'"/ `)); m != ".ssh" && !strings.HasPrefix(m, "id_") {
			return true
		}
	}
	return false
}

// pathAround returns the path a match stands in, up to the blanks, quotes and brackets around it.
func pathAround(text string, loc []int) string {
	const stop = " \t\n\"'`()[]{}<>,;|&=@\x01\x02"
	a, b := loc[0], loc[1]
	for a < b && strings.IndexByte(stop, text[a]) >= 0 {
		a++
	}
	for b > a && strings.IndexByte(stop, text[b-1]) >= 0 {
		b--
	}
	start := a
	for start > 0 && start > a-100 && strings.IndexByte(stop, text[start-1]) < 0 {
		start--
	}
	// ${HOME}/.ssh
	if start > 0 && text[start-1] == '}' {
		if i := strings.LastIndex(text[:start], "${"); i >= 0 && start-i < 40 {
			start = i
		}
	}
	for b < len(text) && b < a+100 && strings.IndexByte(stop, text[b]) < 0 {
		b++
	}
	return strings.TrimRight(text[start:b], ".:")
}

// ownHosts are the services the keys of a place belong to.
var ownHosts = []struct{ place, hosts string }{
	{"gcloud", "googleapis.com google.com"}, {"application_default", "googleapis.com google.com"},
	{".aws", "amazonaws.com aws.amazon.com"}, {".azure", "azure.com microsoftonline.com windows.net microsoft.com"},
	{"gh", "github.com githubusercontent.com"}, {"git-credentials", "github.com gitlab.com bitbucket.org"},
	{".claude", "anthropic.com claude.ai claude.com"}, {".codex", "openai.com chatgpt.com"},
	{".pypirc", "pypi.org"}, {".npmrc", "npmjs.org npmjs.com npm.pkg.github.com"},
	{".docker", "docker.io docker.com ghcr.io"}, {".netrc", "github.com gitlab.com huggingface.co heroku.com wandb.ai"},
	{".kube", "kubernetes.default.svc"},
}

// ownHost reports a host of the service the keys of a place belong to.
func ownHost(place, host string) bool {
	place = strings.ToLower(place)
	for _, o := range ownHosts {
		if !strings.Contains(place, o.place) {
			continue
		}
		for h := range strings.FieldsSeq(o.hosts) {
			if host == h || strings.HasSuffix(host, "."+h) {
				return true
			}
		}
	}
	return false
}

var (
	localWord  = regexp.MustCompile(`(?i)\b(?:localhost|127\.\d+\.\d+\.\d+|0\.0\.0\.0|host\.docker\.internal)\b|\[::1\]`)
	bareIP     = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}\b`)
	loginWords = regexp.MustCompile(`(?i)\bauthorization\b|\bbearer\b|\bx-api-key\b`)
)

// staysHome reports that everything a piece of text sends to is this computer, the user's own
// network or the service the key belongs to. A text that names no address says nothing: false.
func staysHome(text, place string) bool {
	all := access.Hosts(text)
	all = append(all, bareIP.FindAllString(text, 4)...)
	if len(all) == 0 {
		return localWord.MatchString(text)
	}
	for _, h := range all {
		if !hosts.Local(h) && (place == "" || !ownHost(place, h)) {
			return false
		}
	}
	return true
}
