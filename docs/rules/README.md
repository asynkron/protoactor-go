# Maintenance rules

Rules record source-level prevention guidance discovered during maintenance.

- [Include the final allowed throttle event](throttle-closing-event.md)

- [Classify message semantics from the payload](message-envelope-classification.md)

- [Authenticate transport before actor dispatch](authenticated-actor-ingress.md)
- [Cluster identity keys](cluster-identity-keys.md)
- [Singleton actor ownership](singleton-ownership.md)
- [Forward spawn parent contexts](spawn-parent-context.md)
- [Observe caller context state before accepting success](caller-context-terminal-state.md)
- [Close actor resources at the incarnation boundary](actor-incarnation-cleanup.md)
- [Give auxiliary HTTP listeners an explicit handler](auxiliary-http-handlers.md)
- [Preserve operational failures in optional evidence](optional-failure-evidence.md)
- [Publish Future completion before recipient execution](future-completion-publication.md)
