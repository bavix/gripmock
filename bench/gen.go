package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
)

const seed = 0x9E3779B97F4A7C15

func shuffle(order []int) {
	state := uint64(seed)

	next := func() uint64 {
		state += 0x9E3779B97F4A7C15
		z := state
		z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
		z = (z ^ (z >> 27)) * 0x94D049BB133111EB

		return z ^ (z >> 31)
	}

	for i := len(order) - 1; i > 0; i-- {
		j := int(next() % uint64(i+1))
		order[i], order[j] = order[j], order[i]
	}
}

type stub struct {
	Service string `json:"service"`
	Method  string `json:"method"`
	Input   struct {
		Equals   map[string]string `json:"equals,omitempty"`
		Contains map[string]string `json:"contains,omitempty"`
		Matches  map[string]string `json:"matches,omitempty"`
		Glob     map[string]string `json:"glob,omitempty"`
	} `json:"input"`
	Output struct {
		Data map[string]string `json:"data"`
	} `json:"output"`
}

func generateDataset(count int, base, csvPath string) error {
	stubs := make([]stub, count)
	contains := make([]stub, count)
	patterns := make([]stub, count)
	globs := make([]stub, count)
	order := make([]int, count)

	for i := range count {
		name := fmt.Sprintf("user-%06d", i)

		data := map[string]string{"message": fmt.Sprintf("Hello, %s!", name)}

		e := stub{Service: "Greeter", Method: "SayHello"}
		e.Input.Equals = map[string]string{"name": name}
		e.Output.Data = data
		stubs[i] = e

		c := stub{Service: "Greeter", Method: "SayHello"}
		c.Input.Contains = map[string]string{"name": name}
		c.Output.Data = data
		contains[i] = c

		m := stub{Service: "Greeter", Method: "SayHello"}
		m.Input.Matches = map[string]string{"name": regexFor(name)}
		m.Output.Data = data
		patterns[i] = m

		g := stub{Service: "Greeter", Method: "SayHello"}
		g.Input.Glob = map[string]string{"name": globFor(name)}
		g.Output.Data = data
		globs[i] = g

		order[i] = i
	}

	shuffle(order)

	csvFile, err := os.Create(csvPath)
	if err != nil {
		return fmt.Errorf("create %s: %w", csvPath, err)
	}
	defer func() { _ = csvFile.Close() }()

	csvWriter := csv.NewWriter(csvFile)
	if err := csvWriter.Write([]string{"name"}); err != nil {
		return fmt.Errorf("write csv header: %w", err)
	}

	for _, idx := range order {
		if err := csvWriter.Write([]string{fmt.Sprintf("user-%06d", idx)}); err != nil {
			return fmt.Errorf("write csv row %d: %w", idx, err)
		}
	}

	csvWriter.Flush()
	if err := csvWriter.Error(); err != nil {
		return fmt.Errorf("flush csv: %w", err)
	}

	for path, set := range map[string][]stub{
		base + "-equals.json":   stubs,
		base + "-contains.json": contains,
		base + "-matches.json":  patterns,
		base + "-glob.json":     globs,
	} {
		if err := writeStubs(path, set); err != nil {
			return err
		}
	}

	return nil
}

func regexFor(name string) string {
	last := len(name) - 1

	return "^" + name[:last] + "[" + name[last:] + "]$"
}

func globFor(name string) string {
	last := len(name) - 1

	return name[:last] + "[" + name[last:] + "]"
}

func writeStubs(path string, set []stub) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()

	if err := json.NewEncoder(f).Encode(set); err != nil {
		return fmt.Errorf("encode %s: %w", path, err)
	}

	return nil
}

type mixedStub struct {
	Service string `json:"service"`
	Method  string `json:"method"`
	Input   struct {
		Equals map[string]any `json:"equals"`
	} `json:"input"`
	Output struct {
		Data map[string]any `json:"data"`
	} `json:"output"`
}

func generateMixedDataset(count int, stubsPath, testsDir string) error {
	if count < 2 {
		return fmt.Errorf("stub count must be at least 2: %d", count)
	}
	if err := os.MkdirAll(testsDir, 0o750); err != nil {
		return fmt.Errorf("create mixed test directory: %w", err)
	}

	productCount := count / 2
	orderCount := count - productCount
	stubs := make([]mixedStub, 0, count)

	productOrder := make([]int, productCount)
	for i := range productOrder {
		productOrder[i] = i
	}
	shuffle(productOrder)
	for _, i := range productOrder {
		productID := fmt.Sprintf("product-%06d", i)
		userID := fmt.Sprintf("user-%06d", i%max(1, productCount/4))
		stub := newMixedStub("GetProduct", map[string]any{
			"product_id": productID,
			"user_id":    userID,
		}, map[string]any{"product_id": "bench-product", "name": "Wireless Headphones", "price": 89.99})
		stubs = append(stubs, stub)
	}

	orderOrder := make([]int, orderCount)
	for i := range orderOrder {
		orderOrder[i] = i
	}
	shuffle(orderOrder)
	for _, i := range orderOrder {
		userID := fmt.Sprintf("user-%06d", i%max(1, orderCount/4))
		paymentMethod := []string{"card", "wallet", "bank_transfer"}[i%3]
		productID := fmt.Sprintf("product-%06d", i)
		items := []any{map[string]any{"product_id": productID, "quantity": 2}}
		stub := newMixedStub("CreateOrder", map[string]any{
			"user_id":        userID,
			"payment_method": paymentMethod,
			"items":          items,
		}, map[string]any{"order_id": "bench-order", "status": "accepted"})
		stubs = append(stubs, stub)
	}

	return writeMixedStubs(stubsPath, stubs)
}

func newMixedStub(method string, input, output map[string]any) mixedStub {
	stub := mixedStub{Service: "EcommerceService", Method: method}
	stub.Input.Equals = input
	stub.Output.Data = output

	return stub
}

func writeMixedStubs(path string, stubs []mixedStub) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()

	if err := json.NewEncoder(f).Encode(stubs); err != nil {
		return fmt.Errorf("encode %s: %w", path, err)
	}

	return nil
}
