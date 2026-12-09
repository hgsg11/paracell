package ticket

type RegisteredTicket struct {
	Issue   string
	Started bool
}

type RegisteredTickets []RegisteredTicket

func (tickets RegisteredTickets) Contains(issue string) bool {
	for _, registered := range tickets {
		if registered.Issue == issue {
			return true
		}
	}
	return false
}

func (tickets RegisteredTickets) WaitingIssues() []string {
	var waiting []string
	for _, registered := range tickets {
		if !registered.Started {
			waiting = append(waiting, registered.Issue)
		}
	}
	return waiting
}

func (tickets RegisteredTickets) StartedIssues() []string {
	var started []string
	for _, registered := range tickets {
		if registered.Started {
			started = append(started, registered.Issue)
		}
	}
	return started
}
