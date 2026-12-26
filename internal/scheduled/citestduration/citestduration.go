// Package citestduration watches the duration of the CI test jobs. This file is a stub that
// names the config keys; the job itself follows.
package citestduration

// WarnMinutesKey is the config key with the minutes a test job may take, or "inf" for no limit.
const WarnMinutesKey = "ci.test_duration_warn_minutes"

// JobNamesKey is the config key with the names of the CI jobs that count as test jobs.
const JobNamesKey = "ci.test_job_names"
