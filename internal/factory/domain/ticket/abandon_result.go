package ticket

type AbandonResult struct {
	RejectedReason string
}

func (r AbandonResult) IsRejected() bool {
	return r.RejectedReason != ""
}
