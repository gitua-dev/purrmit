//go:build !race

package checks

// raceDetector tells tests with a time limit that everything runs many times slower.
const raceDetector = false
