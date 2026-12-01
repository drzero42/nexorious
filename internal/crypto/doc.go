// Package crypto encrypts secrets at rest with AES-256-GCM. An Encrypter is
// built once from DB_ENCRYPTION_KEY (at least 32 bytes, hashed to the AES key)
// and passed to the code that stores secrets: storefront sign-ins (through
// internal/storefront) and notification channel URLs. Ciphertext is
// "enc:v1:" plus base64 of the nonce and sealed data; Decrypt rejects a value
// without that prefix, a wrong key, or tampered data.
package crypto
