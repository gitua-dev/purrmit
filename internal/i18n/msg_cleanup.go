package i18n

// DoctorLeftovers is the line of `purrmit doctor` about what the cleanup at every start still has
// to delete (a delete the system refused so far). The number stands after a colon so that no word
// has to agree with it.
var DoctorLeftovers = M(
	"Збережених копій, які вже не потрібні, ще не видалено: {n}. purrmit спробує ще раз під час наступного запуску.",
	"Saved copies no longer needed, not deleted yet: {n}. purrmit tries again at the next start.")
