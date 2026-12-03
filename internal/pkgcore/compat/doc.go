// Package compat reads the files of format 3 and earlier as the reference implementation does
// (protocol/compatibility.md §2 and §3):
//
//   - a tooth.json of format 1, 2 or 3 (formats 1 and 2 first read as format
//     3 by package migrate) is read, for an environment, as the format 4
//     package file Section 2 derives from it (Tooth.Derive, ports
//     the reference implementation);
//   - a tooth_lock.json at the root of a workspace without a state file
//     is read as the state file Section 3 derives from it
//     (ReadToothLock, DeriveWorkspace; ports
//     the reference implementation).
//
// Errors: a *FormatError is the reference implementation's PackageFormatException (the tooth.json
// cannot be read for the environment). Any other error from Derive is a
// tooth.json the reference implementation itself fails on with an unexpected exception (a JSON
// null where its format 3 model dereferences a value); callers treat it as a
// failure of the operation, as the reference implementation does.
package compat
