## AI Generated Content. Please report issues

# Go Example: Message Scheduling with Proto.Actor

## Introduction
This Go example showcases message scheduling in the Proto.Actor framework. It demonstrates various ways to schedule and cancel message delivery to actors.

## Description
The program sets up an actor system and uses the scheduler to send and request messages repeatedly, then cancels those schedules. The actor logs a randomly selected greeting from `HelloMessages` alongside an incrementing counter. The example also schedules a one-shot log message and demonstrates cancelling a one-shot request. See [main.go](main.go) for details; greeting choices, message counts and timer ordering can vary between runs.

## Setup
Use Go 1.26.0 or later, as required by this example's [go.mod](go.mod), and a checkout of this repository. The example has its own Go module; its `replace` directive points Proto.Actor to `../..`, so it uses the repository source in your checkout.

## Running the Example

From the repository root, run:

```bash
cd examples/scheduler
go run .
```

Run in an interactive terminal. After the scheduling demonstration, the program waits at `console.ReadLine()`; press Enter to exit.

## Additional Notes
- The example uses the `scheduler` package for sending and requesting messages at regular intervals.
- The ability to cancel scheduled messages is also demonstrated, which is useful for dynamic scheduling scenarios.
- This example is ideal for developers looking to implement time-based message scheduling in their Go applications using Proto.Actor.

This example provides a comprehensive demonstration of using a message scheduler in a Go application with the Proto.Actor framework.
