package oauth2

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"math/big"

	"github.com/kaleb-white/letthemknow/message-server/models"
)

func DecodeModulo(moduloString string) (*big.Int, error) {
	moduloBigEndian, err := base64.RawURLEncoding.DecodeString(moduloString)
	if err != nil {
		return nil, err
	}

	var modulo big.Int
	modulo.SetBytes(moduloBigEndian)
	return &modulo, nil	
}

func setByteSliceToLenEight(b []byte) []byte {
	out := make([]byte, 8)
	l := len(b)
	for i := 7; i >= 0; i-- {
		// Needs padded
		if i > l - 1 {
			out[7-i] = 00
			continue
		}
		out[7-i] = b[i]
	}

	return out
}

func DecodeExponent(exponentString string) (int, error) {
	exponentBigEndian, err := base64.RawURLEncoding.DecodeString(exponentString)
	if err != nil {
		return 0, err
	}

	paddedExponentBigEndian := setByteSliceToLenEight(exponentBigEndian)
	

	return int(binary.BigEndian.Uint64(paddedExponentBigEndian)), nil
}

type RS256 struct{}

func (_ RS256) Validate(message []byte, signature []byte, key *models.JWK) error {
	exponent, err := DecodeExponent(key.RsaPublicKeyExponent)
	if err != nil {
		return  err
	}

	modulo, err := DecodeModulo(key.RsaPublicKeyModulo)
	if err != nil {
		return err
	}

	publicKey := rsa.PublicKey{
		E: exponent,
		N: modulo,
	}

	hashed := sha256.Sum256(message)
	return rsa.VerifyPKCS1v15(&publicKey, crypto.SHA256, hashed[:], signature)
}
