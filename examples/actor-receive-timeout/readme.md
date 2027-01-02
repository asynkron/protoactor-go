## AI Generated Content. Please report issues

# Go Example: Receive Timeout with Proto.Actor

## Introduction
This Go example showcases the use of receive timeout in the Proto.Actor framework. It demonstrates how to handle timeouts and messages that do not influence the receive timeout.

## Description
The program sets up an actor that uses `SetReceiveTimeout` to trigger actions if no messages are received within a specified duration. It also introduces a custom message type, `NoInfluence`, that does not reset the receive timeout. This example is useful for understanding timeout handling in actor-based systems.

## Setup
Install Go 1.26.0 or later, as required by this example's [go.mod](go.mod), and use a checkout of this repository.

The example is a separate Go module. Its `replace github.com/asynkron/protoactor-go => ../..` directive uses Proto.Actor from the repository checkout. No separate Proto.Actor installation or dependency upgrade is needed.

## Running the Example

From the repository root, run:

```bash
cd examples/actor-receive-timeout
go run .
```

## Interactive Walkthrough

The phases in [main.go](main.go) are:

1. The actor sets a one-second receive timeout. The program sends six ordinary `hello` messages, spaced 500 milliseconds apart. These messages reset the timeout. While waiting at a prompt, the actor can log `ReceiveTimeout` notifications.
2. At `hit [return] to send no-influence messages`, press Enter. The program sends six `NoInfluence` messages, also spaced 500 milliseconds apart. Their `NotInfluenceReceiveTimeout` method means they do not reset the timeout, so timeout notifications can continue while these messages are processed.
3. At `hit [return] to send a message to cancel the timeout`, press Enter. The program sends `cancel`; the actor prints `Cancelling` and calls `CancelReceiveTimeout`.
4. At `hit [return] to finish`, press Enter. The program stops the actor and exits.

The number and ordering of timeout log messages depend on scheduling and how long you wait before pressing Enter.
