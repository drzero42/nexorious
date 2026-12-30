// Package amazongames is the Amazon Games storefront, read through
// go-amazongames, a client for Amazon's own services. It needs nothing
// installed and nothing configured.
//
// The sign-in is Amazon's own (SignIn), which the caller stores encrypted. A
// connect takes two calls with the player's browser in between, and registers
// a device named Nexorious on the player's Amazon account; signing out removes
// it. A sync renews the sign-in when its access token is about to run out, or
// when Amazon refuses the token early, and hands the renewed one to the caller
// to store before it goes on. A stored sign-in without a refresh token, or one
// Amazon no longer renews, is a credentials failure. The package has no
// database access.
//
// The library is every entitlement of the account, over as many pages as
// Amazon gives it in. It is read whole before any of it is handed on, so a
// page that fails never leaves a partial library, whose missing games the sync
// would mark as removed. An entitlement is a Windows game, one per Amazon
// product id, matched by title.
//
// go-amazongames paces the requests and waits out a rate limit for a while; one
// it could not wait out fails the sync with storefrontadapter.ErrRateLimited,
// and a failed name lookup with storefrontadapter.ErrNameLookup.
package amazongames
