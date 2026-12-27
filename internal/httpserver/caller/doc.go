// Package caller is who sent a request: the [Principal] the authentication stage establishes, the context
// that carries it ([PrincipalFrom], [WithPrincipal], [WithBastion], [WithKeptAnswer], [WithPrincipalNote]), [Stage], which is
// stage 6 of httpserver.Chain (R-ARCH-005), the source of an audit event ([SourceFrom]) and the content
// headers that depend on how the caller authenticated ([ContentWriterFor]).
//
// It is the part of the edge layer that knows the identity model (token scopes, CI claims, audit). The core
// of internal/httpserver does not import it, so a listener chain without authentication, the Bastion's,
// carries none of it.
package caller
