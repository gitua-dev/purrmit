package i18n

// DoctorUnnamed is the line of `purrmit doctor` about what no row of the history of changes names
// any more (the history was lost or put back from an older copy): saved copies and folders of
// skills purrmit moved away. purrmit never deletes them by itself. The number stands after a colon
// so that no word has to agree with it.
var DoctorUnnamed = M(
	"Збережених копій і перенесених папок, яких не називає жоден запис історії змін: {n}. purrmit сам їх не видаляє, вони лежать у {path}.",
	"Saved copies and moved folders that no row of the history of changes names: {n}. purrmit does not delete them by itself; they are in {path}.")
