// Package sticky builds a scrolling list of sections whose header stays pinned to the top of
// the viewport while its section scrolls, and is pushed off by the next section's header.
//
// It is built on the public gpui API only: a ScrollHandle tracks the list, and the pinned copy
// of the header is laid out and painted over the viewport after the list. Rows and headers may
// have any height. Keyboard focus reveal keeps rows clear of the pinned header through the
// container's top scroll padding.
package sticky
