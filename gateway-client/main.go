package main

import (
	"bytes"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/cloudflare/circl/kem/schemes"
)

type ETSIKeyRequest struct {
	Number int `json:"number"`
	Size   int `json:"size"`
}

type ETSIKeyResponse struct {
	Keys []struct {
		KeyID string `json:"key_ID"`
		Key   string `json:"key"`
	} `json:"keys"`
}

func fetchQKDKey() ([]byte, error) {
	cert, err := tls.LoadX509KeyPair("./certs/client-cert.pem", "./certs/client-key.pem")
	if err != nil {
		return nil, fmt.Errorf("failed to load client cert: %v", err)
	}

	caCert, err := os.ReadFile("./certs/ca-cert.pem")
	if err != nil {
		return nil, fmt.Errorf("failed to read CA certificate: %v", err)
	}
	caCertPool := x509.NewCertPool()
	caCertPool.AppendCertsFromPEM(caCert)

	tlsConfig := &tls.Config{
		Certificates: []tls.Certificate{cert},
		RootCAs:      caCertPool,
		ServerName:   "localhost", // Matches the SAN
	}

	client := &http.Client{
		Transport: &http.Transport{TLSClientConfig: tlsConfig},
		Timeout:   2 * time.Second, // Strict timeout to ensure fast failover
	}

	reqBody, _ := json.Marshal(ETSIKeyRequest{Number: 1, Size: 256})

	resp, err := client.Post("https://localhost:8443/api/v1/keys/encapsulate", "application/json", bytes.NewBuffer(reqBody))
	if err != nil {
		return nil, fmt.Errorf("network or mTLS error: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("QKD KMS returned error code: %d", resp.StatusCode)
	}

	body, _ := io.ReadAll(resp.Body)
	var qkdResp ETSIKeyResponse
	json.Unmarshal(body, &qkdResp)

	if len(qkdResp.Keys) == 0 {
		return nil, fmt.Errorf("empty key payload")
	}

	keyBytes, err := base64.StdEncoding.DecodeString(qkdResp.Keys[0].Key)
	if err != nil {
		return nil, err
	}

	fmt.Printf("[+] mTLS Validated. QKD Link Active: Received Key ID: %s\n", qkdResp.Keys[0].KeyID)
	return keyBytes, nil
}

func performPQCFallback() ([]byte, error) {
	fmt.Println("[!] WARNING: QKD Link degraded or offline. Triggering Hybrid PQC Fallback...")

	scheme := schemes.ByName("Kyber768-X25519")
	if scheme == nil {
		return nil, fmt.Errorf("Kyber768-X25519 scheme not found")
	}

	pk, _, err := scheme.GenerateKeyPair()
	if err != nil {
		return nil, err
	}

	_, sharedSecret, err := scheme.Encapsulate(pk)
	if err != nil {
		return nil, err
	}

	fmt.Println("[+] PQC Fallback Successful: Secured using Kyber768-X25519.")
	return sharedSecret, nil
}

func main() {
	fmt.Println("--- Starting Cryptographic Gateway ---")

	key, err := fetchQKDKey()
	if err != nil {
		fmt.Printf("[-] QKD Attempt Failed: %v\n", err)

		key, err = performPQCFallback()
		if err != nil {
			log.Fatalf("[-] CRITICAL: Both QKD and PQC fallback failed: %v", err)
		}
	}

	fmt.Printf("\nFinal Symmetric Key Established: %x...\n", key[:16])
}
