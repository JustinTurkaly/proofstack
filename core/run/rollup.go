package run

// ScenarioStatus rolls a scenario's steps up into one status: errored if
// any step errored, failed if any failed, passed if any passed, else skipped.
func ScenarioStatus(steps []Step) string {
	status := Skipped
	for _, s := range steps {
		switch s.Status {
		case Errored:
			return Errored
		case Failed:
			status = Failed
		case Passed:
			if status == Skipped {
				status = Passed
			}
		}
	}
	return status
}

// RollUp counts every step's status and gives the run's overall status.
func RollUp(scs []Scenario) (string, Summary) {
	var sum Summary
	for _, sc := range scs {
		for _, s := range sc.Steps {
			switch s.Status {
			case Passed:
				sum.Passed++
			case Failed:
				sum.Failed++
			case Skipped:
				sum.Skipped++
			case Errored:
				sum.Errored++
			}
		}
	}
	switch {
	case sum.Failed > 0:
		return Failed, sum
	case sum.Errored > 0:
		return Errored, sum
	case sum.Passed == 0:
		return Skipped, sum
	}
	return Passed, sum
}
