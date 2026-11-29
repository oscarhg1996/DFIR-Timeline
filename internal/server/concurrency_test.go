package server

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
)

func TestConcurrentHTTPLaunchExchange(t *testing.T) {
	baseURL, manager, client := startIntegrationServer(t)

	launchToken := manager.launchToken

	const attempts = 100

	payload, err := json.Marshal(map[string]string{
		"launch_token": launchToken,
	})
	if err != nil {
		t.Fatal("request encoding failed")
	}

	type exchangeResult struct {
		status int
		token  string
		err    error
	}

	results := make(chan exchangeResult, attempts)
	start := make(chan struct{})

	var wg sync.WaitGroup

	for i := 0; i < attempts; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()

			<-start

			request, err := http.NewRequest(
				http.MethodPost,
				baseURL+"/api/session/exchange",
				strings.NewReader(string(payload)),
			)

			if err != nil {
				results <- exchangeResult{err: err}
				return
			}

			request.Header.Set("Origin", baseURL)
			request.Header.Set(
				"Content-Type",
				"application/json",
			)

			response, err := client.Do(request)
			if err != nil {
				results <- exchangeResult{err: err}
				return
			}
			defer response.Body.Close()

			body, err := io.ReadAll(response.Body)
			if err != nil {
				results <- exchangeResult{err: err}
				return
			}

			result := exchangeResult{
				status: response.StatusCode,
			}

			if response.StatusCode == http.StatusOK {
				var exchange launchExchangeResponse

				if err := json.Unmarshal(
					body, &exchange,
				); err != nil {
					results <- exchangeResult{err: err}
					return
				}

				result.token = exchange.SessionToken
			}

			results <- result
		}()
	}

	close(start)

	wg.Wait()
	close(results)

	successful := 0
	rejected := 0
	failed := 0

	var sessionToken string

	for result := range results {
		if result.err != nil {
			failed++
			continue
		}

		switch result.status {
		case http.StatusOK:
			successful++
			sessionToken = result.token

		case http.StatusUnauthorized:
			rejected++

		default:
			t.Errorf(
				"unexpected HTTP status: %d",
				result.status,
			)
		}
	}

	t.Logf(
		"Attempts: %d, successful: %d, rejected: %d, failed: %d",
		attempts,
		successful,
		rejected,
		failed,
	)

	if failed != 0 {
		t.Errorf("HTTP request failures: %d", failed)
	}

	if successful != 1 {
		t.Errorf(
			"successful exchanges = %d; expected exactly 1",
			successful,
		)
	}

	if rejected != attempts-1 {
		t.Errorf(
			"rejected exchanges = %d; expected %d",
			rejected,
			attempts-1,
		)
	}

	if len(sessionToken) != encodedTokenLength {
		t.Fatal("successful exchange returned invalid credential")
	}

	if tokensMatch(launchToken, sessionToken) {
		t.Fatal("launch credential reused as session credential")
	}

	// Verify that the winning session still works after
	// all concurrent replay attempts have completed.
	request, err := http.NewRequest(
		http.MethodGet,
		baseURL+"/api/session/status",
		nil,
	)
	if err != nil {
		t.Fatal("status request creation failed")
	}

	request.Header.Set(
		"Authorization",
		"Bearer "+sessionToken,
	)

	response, err := client.Do(request)
	if err != nil {
		t.Fatal("session status request failed")
	}
	defer response.Body.Close()

	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal("session status response read failed")
	}

	if response.StatusCode != http.StatusOK {
		t.Error("winning session was rejected")
	}

	if string(body) != `{"authenticated":true}` {
		t.Error("unexpected session status response")
	}
}
