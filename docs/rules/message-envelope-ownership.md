# Request envelope ownership

When a request API replaces the sender of a caller-supplied `MessageEnvelope`,
use `requestEnvelope` to retain the payload and copy the headers before sender
middleware runs. The explicit sender replaces the envelope sender, including
when it is nil. Wrapping the envelope as a new payload hides message metadata
from shallow receiver accessors and sender middleware.

Keep unwrapping shallow. Do not propagate implicit root-context headers as part
of this contract. Protect changes through real actor delivery and reply routing,
including middleware header edits that must leave the caller's input unchanged.
`TestRequest_Delivery` covers root and actor custom-sender dispatch as well as
ordinary actor requests, whose sender must be the requesting actor itself.
