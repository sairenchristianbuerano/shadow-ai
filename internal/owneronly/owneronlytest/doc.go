// Package owneronlytest checks, in tests, that a folder or file is private
// to the user the tests run as, the way package owneronly leaves it: mode
// 0700 or 0600 on Unix, and on Windows a protected access list with one
// entry for that user.
package owneronlytest
