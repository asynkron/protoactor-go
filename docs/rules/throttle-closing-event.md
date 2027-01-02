# Include the final allowed throttle event

Consumers of actor.NewThrottle and actor.NewThrottleWithLogger must allow both
Open and Closing when applying an event budget. Closing denotes the final
allowed event; only Closed denotes an excess event. Checking only Open silently
loses one event per period and loses every event when the budget is one.

Protect the consumer's observable output at budgets one and greater than one,
including suppression beyond the limit. Use virtual time when testing period
reset. TestDeadLetterLogBudget in actor/deadletter_test.go owns this regression
for dead-letter logging; throttle state and response contracts have separate
coverage.
