package pkg

import "testing"

func TestIsWebsiteCustomerNotification(t *testing.T) {
	zero := 0
	fifteen := 15
	tests := []struct {
		name         string
		notification asaasNotification
		want         bool
	}{
		{name: "payment created", notification: asaasNotification{Event: "PAYMENT_CREATED"}, want: true},
		{name: "due date day", notification: asaasNotification{Event: "PAYMENT_DUEDATE_WARNING", ScheduleOffset: &zero}, want: true},
		{name: "due date early", notification: asaasNotification{Event: "PAYMENT_DUEDATE_WARNING", ScheduleOffset: &fifteen}, want: false},
		{name: "overdue day", notification: asaasNotification{Event: "PAYMENT_OVERDUE", ScheduleOffset: &zero}, want: true},
		{name: "payment received", notification: asaasNotification{Event: "PAYMENT_RECEIVED"}, want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := isWebsiteCustomerNotification(test.notification); got != test.want {
				t.Fatalf("isWebsiteCustomerNotification() = %v, want %v", got, test.want)
			}
		})
	}
}
