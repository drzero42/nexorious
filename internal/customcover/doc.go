// Package customcover holds what a Custom cover is apart from the Game it
// belongs to: turning an uploaded image into the stored cover (Process), the
// files under STORAGE_PATH (Dir, Save, Open, Path), and how every read of a
// user's Game picks between it and IGDB's cover (Columns, Pick).
//
// The column user_games.custom_cover names the file; internal/usergame is the
// only writer of it, but a restore loads the column as the Backup has it, so
// a cover is opened only through Open, which serves nothing outside the cover
// directory. Every upload gets a new name, so a replaced cover has a
// new URL and no browser shows the old one. A file no Game refers to any more
// is left where it is: the nightly cleanup (internal/scheduler) deletes it.
//
// An uploaded image is untrusted. Its type comes from its content, its pixel
// dimensions are checked before anything is decoded, and one image is decoded
// at a time, so uploads cannot exhaust the server's memory. What is stored is
// always a JPEG this package encoded: nothing of the uploaded file is kept.
package customcover
