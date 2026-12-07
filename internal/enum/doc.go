// Package enum holds the string enums shared by the API, the workers and the
// filters: play status (with the beaten and finished subsets), ownership
// status (with its Rank), the sync frequencies (with their Interval) and the
// change types a sync or import Job records.
// Each mirrors a database column; the All*/…Strings helpers feed validation
// and SQL IN clauses.
package enum
