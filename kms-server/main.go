package main

import (
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"math"
	"math/big"
	"net/http"
	"os"

	"github.com/google/uuid"
)

// --- ETSI 014 Data Structures ---

type ETSIKeyRequest struct {
	Number int `json:"number"`
	Size   int `json:"size"`
}

type ETSIKeyResponse struct {
	Keys []KeyData `json:"keys"`
}

type KeyData struct {
	KeyID string `json:"key_ID"`
	Key   string `json:"key"`
}

// --- Quantum Hardware Simulator ---

type QuantumHardware struct {
	FiberLengthKM        float64
	AttenuationDBPerKM   float64
	QuantumEfficiency    float64
	DarkCountProbability float64
}

func (hw *QuantumHardware) GenerateRawKey(requestedBits int) ([]byte, float64, error) {
	// T = 10^(-(alpha * L) / 10)
	exponent := -(hw.AttenuationDBPerKM * hw.FiberLengthKM) / 10.0
	transmittance := math.Pow(10, exponent)
	detectionProb := transmittance * hw.QuantumEfficiency

	siftedBits := make([]byte, 0)
	errorCount := 0
	totalSifted := 0

	for len(siftedBits) < requestedBits {
		aliceBit := randomBit()
		aliceBase := randomBit()
		bobBase := randomBit()

		photonDetected := false
		bitFlipped := false

		if randomFloat() < detectionProb {
			photonDetected = true
		}

		if !photonDetected && randomFloat() < hw.DarkCountProbability {
			photonDetected = true
			if randomBit() != aliceBit {
				bitFlipped = true
			}
		}

		if photonDetected && aliceBase == bobBase {
			totalSifted++
			if bitFlipped {
				errorCount++
				siftedBits = append(siftedBits, 1-aliceBit)
			} else {
				siftedBits = append(siftedBits, aliceBit)
			}
		}
	}

	actualQBER := 0.0
	if totalSifted > 0 {
		actualQBER = float64(errorCount) / float64(totalSifted)
	}

	return packBitsToBytes(siftedBits, requestedBits), actualQBER, nil
}

func randomBit() byte {
	val, _ := rand.Int(rand.Reader, big.NewInt(2))
	return byte(val.Int64())
}

func randomFloat() float64 {
	max := big.NewInt(1000000)
	val, _ := rand.Int(rand.Reader, max)
	return float64(val.Int64()) / 1000000.0
}

func packBitsToBytes(bits []byte, bitLength int) []byte {
	byteLen := bitLength / 8
	if bitLength%8 != 0 {
		byteLen++
	}
	bytes := make([]byte, byteLen)
	for i := 0; i < bitLength; i++ {
		if bits[i] == 1 {
			bytes[i/8] |= 1 << (7 - (i % 8))
		}
	}
	return bytes
}

// --- HTTP Handler & mTLS Setup ---

func handleEncapsulate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req ETSIKeyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request", http.StatusBadRequest)
		return
	}

	// Tweak FiberLengthKM here to simulate environmental failure (e.g., set to 150.0 to break the link)
	hw := &QuantumHardware{
		FiberLengthKM:        150.0,   // 50km link
		AttenuationDBPerKM:   0.2,     // Standard telecom fiber
		QuantumEfficiency:    0.10,    // 15% detector efficiency
		DarkCountProbability: 0.00005, // Baseline noise
	}

	keyBytes, actualQBER, err := hw.GenerateRawKey(req.Size)
	if err != nil {
		http.Error(w, "Hardware simulation error", http.StatusInternalServerError)
		return
	}

	fmt.Printf("[Hardware Sim] Distance: %.1f km | QBER: %.2f%%\n", hw.FiberLengthKM, actualQBER*100)

	// Threshold enforcement
	if actualQBER > 0.11 {
		errMsg := fmt.Sprintf("Quantum link compromised: QBER %.2f%% exceeds 11%%", actualQBER*100)
		fmt.Println("[-] " + errMsg)
		http.Error(w, errMsg, http.StatusServiceUnavailable)
		return
	}

	resp := ETSIKeyResponse{
		Keys: []KeyData{
			{
				KeyID: uuid.New().String(),
				Key:   base64.StdEncoding.EncodeToString(keyBytes),
			},
		},
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(resp)
	fmt.Println("[+] Key successfully encapsulated and served.")
}

func main() {
	http.HandleFunc("/api/v1/keys/encapsulate", handleEncapsulate)

	caCert, err := os.ReadFile("./certs/ca-cert.pem")
	if err != nil {
		log.Fatalf("Failed to read CA certificate: %v", err)
	}

	caCertPool := x509.NewCertPool()
	caCertPool.AppendCertsFromPEM(caCert)

	tlsConfig := &tls.Config{
		ClientCAs:  caCertPool,
		ClientAuth: tls.RequireAndVerifyClientCert,
	}

	server := &http.Server{
		Addr:      ":8443",
		TLSConfig: tlsConfig,
	}

	fmt.Println("Mock QKD KMS Server running on :8443 with physics simulator and strict mTLS...")
	log.Fatal(server.ListenAndServeTLS("./certs/server-cert.pem", "./certs/server-key.pem"))
}
