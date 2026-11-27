package scoring

import (
	"context"
	"encoding/json"
	"time"

	"github.com/nexor/parallax/graph"
)

type Transaction struct {
	ID         string    `json:"transactionId"`
	SenderID   string    `json:"senderAccount"`
	ReceiverID string    `json:"receiverAccount"`
	Amount     float64   `json:"amount"`
	Timestamp  time.Time `json:"-"`
	DeviceID   string    `json:"deviceId,omitempty"`
	MerchantID string    `json:"merchantId,omitempty"`
	Location   Location  `json:"location,omitempty"`
}

func (t *Transaction) UnmarshalJSON(data []byte) error {
	aux := struct {
		TxID       string          `json:"transactionId"`
		AltID      string          `json:"id"`
		SenderAcct string          `json:"senderAccount"`
		AltSender  string          `json:"senderId"`
		RecvAcct   string          `json:"receiverAccount"`
		AltRecv    string          `json:"receiverId"`
		Amount     float64         `json:"amount"`
		RawTime    json.RawMessage `json:"timestamp"`
		DeviceID   string          `json:"deviceId"`
		MerchantID string          `json:"merchantId"`
		Location   Location        `json:"location"`
	}{}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	if aux.TxID != "" {
		t.ID = aux.TxID
	} else {
		t.ID = aux.AltID
	}
	if aux.SenderAcct != "" {
		t.SenderID = aux.SenderAcct
	} else {
		t.SenderID = aux.AltSender
	}
	if aux.RecvAcct != "" {
		t.ReceiverID = aux.RecvAcct
	} else {
		t.ReceiverID = aux.AltRecv
	}
	t.Amount = aux.Amount
	t.DeviceID = aux.DeviceID
	t.MerchantID = aux.MerchantID
	t.Location = aux.Location

	if len(aux.RawTime) > 0 {
		var sec float64
		if err := json.Unmarshal(aux.RawTime, &sec); err == nil {
			t.Timestamp = time.Unix(int64(sec), int64((sec-float64(int64(sec)))*1e9))
		} else {
			var str string
			if err := json.Unmarshal(aux.RawTime, &str); err == nil {
				if parsed, err := time.Parse(time.RFC3339, str); err == nil {
					t.Timestamp = parsed
				}
			}
		}
	}
	if t.Timestamp.IsZero() {
		t.Timestamp = time.Now()
	}
	return nil
}

type Location struct {
	Lat float64
	Lon float64
}

// History mock for the sake of the rules
type UserHistory interface {
	GetAverageAmount(ctx context.Context, userID string) (float64, error)
	HasSeenDevice(ctx context.Context, userID, deviceID string) (bool, error)
	GetBankTransfersCount(ctx context.Context, userID string, duration time.Duration) (int, error)
	GetUsualLocation(ctx context.Context, userID string) (Location, error)
	HasPaidReceiver(ctx context.Context, senderID, receiverID string) (bool, error)
}

type RuleResult struct {
	Name         string `json:"rule"`
	Contribution int    `json:"contribution"`
}

func EvaluateRules(ctx context.Context, txn Transaction, history UserHistory, ge graph.GraphEngine) []RuleResult {
	var results []RuleResult

	// 1. IsUnusualHour (+20 pts)
	hour := txn.Timestamp.Hour()
	if hour < 6 || hour > 23 { // simple mock for outside normal 2-sigma window
		results = append(results, RuleResult{"UNUSUAL_HOUR", 20})
	}

	// 2. IsAmountAnomaly (+30 pts)
	avgAmt, _ := history.GetAverageAmount(ctx, txn.SenderID)
	if avgAmt > 0 && txn.Amount > 5*avgAmt {
		results = append(results, RuleResult{"AMOUNT_ANOMALY", 30})
	}

	// 3. IsNewDevice (+25 pts)
	seenDevice, _ := history.HasSeenDevice(ctx, txn.SenderID, txn.DeviceID)
	if !seenDevice {
		results = append(results, RuleResult{"NEW_DEVICE", 25})
	}

	// 4. IsMerchantIsolated (+15 pts)
	mutual, _ := ge.GetMutualConnectionsCount(ctx, txn.SenderID, txn.MerchantID)
	if txn.MerchantID != "" && mutual == 0 {
		results = append(results, RuleResult{"MERCHANT_ISOLATION", 15})
	}

	// 5. IsVelocitySpike (+35 pts)
	banks, _ := history.GetBankTransfersCount(ctx, txn.SenderID, 10*time.Minute)
	if banks > 3 {
		results = append(results, RuleResult{"VELOCITY_SPIKE", 35})
	}

	// 6. IsNewLocation (+10 pts)
	usualLoc, _ := history.GetUsualLocation(ctx, txn.SenderID)
	dist := calculateDistance(usualLoc, txn.Location) // > 100km
	if dist > 100.0 {
		results = append(results, RuleResult{"NEW_LOCATION", 10})
	}

	// 7. IsFirstTimeReceiver (+10 pts)
	hasPaid, _ := history.HasPaidReceiver(ctx, txn.SenderID, txn.ReceiverID)
	if !hasPaid {
		results = append(results, RuleResult{"FIRST_TIME_RECEIVER", 10})
	}

	return results
}

func calculateDistance(l1, l2 Location) float64 {
	if l1.Lat == 0 && l1.Lon == 0 {
		return 0 // unknown
	}
	dLat := l1.Lat - l2.Lat
	dLon := l1.Lon - l2.Lon
	distDeg := dLat*dLat + dLon*dLon
	return 111.0 * distDeg 
}
