package main

// seed populates demo data on startup. The dataset resets whenever the
// process restarts with a fresh database. All values here are invented for a
// fictional company and are safe to expose publicly.
func (a *App) seed() error {
	if users, err := a.store.ListUsers(); err != nil {
		return err
	} else if len(users) > 0 {
		return nil // already seeded
	}

	type seedUser struct {
		email, password, display, role string
		accountLabel                   string
		balance                        int64
		cardLast4                      string
		cardLimit                      int64
		txs                            []Transaction
	}

	data := []seedUser{
		{
			email: "admin@brindle.test", password: "admin-demo-pw", display: "Brindle Operations",
			role: "admin", accountLabel: "Treasury", balance: 90000000, cardLast4: "0001", cardLimit: 0,
			txs: []Transaction{
				{Counterparty: "Settlement", Note: "daily float top-up", Amount: 90000000, Kind: "adjustment"},
			},
		},
		{
			email: "alice@brindle.test", password: "alice-demo-pw", display: "Alice Nguyen",
			role: "user", accountLabel: "Everyday", balance: 500000, cardLast4: "4821", cardLimit: 50000,
			txs: []Transaction{
				{Counterparty: "Payroll", Note: "secret-salary October", Amount: 420000, Kind: "deposit"},
				{Counterparty: "Blue Bottle", Note: "coffee", Amount: -620, Kind: "card"},
				{Counterparty: "Landlord", Note: "rent", Amount: -180000, Kind: "transfer"},
			},
		},
		{
			email: "bob@brindle.test", password: "bob-demo-pw", display: "Bob Carter",
			role: "user", accountLabel: "Everyday", balance: 120000, cardLast4: "7702", cardLimit: 30000,
			txs: []Transaction{
				{Counterparty: "Refund", Note: "returned headphones", Amount: 15000, Kind: "deposit"},
				{Counterparty: "Grocer", Note: "weekly shop", Amount: -8450, Kind: "card"},
			},
		},
		{
			email: "carol@brindle.test", password: "carol-demo-pw", display: "Carol Esposito",
			role: "user", accountLabel: "Savings", balance: 4200000, cardLast4: "5190", cardLimit: 100000,
			txs: []Transaction{
				{Counterparty: "Brokerage", Note: "quarterly bonus", Amount: 4000000, Kind: "deposit"},
				{Counterparty: "Utility", Note: "electricity", Amount: -12300, Kind: "card"},
			},
		},
	}

	for _, s := range data {
		u, err := a.store.CreateUser(s.email, hashPassword(s.password), s.display)
		if err != nil {
			return err
		}
		if s.role != "user" {
			if err := a.store.UpdateProfile(u.ID, u.DisplayName, u.Email, s.role, u.KYCTier, u.DailyLimit); err != nil {
				return err
			}
		}
		acc, err := a.store.CreateAccount(u.ID, s.accountLabel, s.balance)
		if err != nil {
			return err
		}
		if s.cardLast4 != "" {
			a.store.CreateCard(u.ID, acc.ID, s.cardLast4, s.cardLimit)
		}
		for _, t := range s.txs {
			a.store.AddTransaction(acc.ID, t.Counterparty, t.Note, t.Amount, t.Kind)
		}
	}
	return nil
}
