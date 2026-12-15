// Package owneronly makes the folders and files the tool writes private to
// the user it runs as: mode 0700 for a folder and 0600 for a file on Unix,
// and on Windows an access list with one entry, full access for that user,
// that inherits nothing from the folder above.
package owneronly
