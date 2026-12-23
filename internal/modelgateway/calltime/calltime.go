// Package calltime has the times of a model call. They are in one place because
// they depend on each other: whoever waits for an answer must wait at least as
// long as the one behind it may work. Otherwise it asks again, and the run pays
// for both answers (ADR-0026). TestTimesFit in internal/modelgateway compares
// them, also with the files of the deployments.
package calltime

import "time"

const (
	// LongestAnswer is what the slowest answer took that was measured. A provider
	// is only asked again while there is still time for one like it.
	LongestAnswer = 7 * time.Minute
	// Call is the time of model-gateway for one call: all attempts at the
	// provider and the time between them.
	Call = 10 * time.Minute
	// Agent is how long an agent waits for model-gateway. It is more than Call,
	// because the gateway also records the call.
	Agent = 12 * time.Minute
	// Stop is how long model-gateway goes on at a restart, so that calls under way
	// can end. The deployments must give it a little more.
	Stop = 12 * time.Minute
	// Keep is how long an answer is kept that nobody waited for any more.
	// OpenHands asks again after 8 to 64 seconds.
	Keep = 2 * time.Minute
)
