package tls

/*
#cgo pkg-config: openssl
#include <openssl/ssl.h>
#include <openssl/err.h>
#include <stdio.h>
#include <string.h>
#include <sys/socket.h>
#include <netinet/in.h>
#include <arpa/inet.h>
#include <unistd.h>
#include <stdlib.h> // For free

// Function to initialize SSL context and load certificates
SSL_CTX* create_ssl_context(const char* cert_path, const char* key_path) {
    SSL_CTX* ctx;

    SSL_library_init();
    OpenSSL_add_all_algorithms();
    SSL_load_error_strings();

    // Use TLS_client_method() and set min/max protocol versions
    ctx = SSL_CTX_new(TLS_client_method());
    if (!ctx) {
        ERR_print_errors_fp(stderr);
        return NULL;
    }

    // Set minimum and maximum protocol versions to TLS 1.2
    if (SSL_CTX_set_min_proto_version(ctx, TLS1_2_VERSION) == 0) {
        ERR_print_errors_fp(stderr);
        SSL_CTX_free(ctx);
        return NULL;
    }
    if (SSL_CTX_set_max_proto_version(ctx, TLS1_2_VERSION) == 0) {
        ERR_print_errors_fp(stderr);
        SSL_CTX_free(ctx);
        return NULL;
    }

    // Set security level to 0 to allow all ciphers, especially less common ones
    SSL_CTX_set_security_level(ctx, 0);

    // Enable legacy server connect for unsafe renegotiation (required by meter)
    SSL_CTX_set_options(ctx, SSL_OP_LEGACY_SERVER_CONNECT);

    // Load client certificate
    if (SSL_CTX_use_certificate_file(ctx, cert_path, SSL_FILETYPE_PEM) <= 0) {
        ERR_print_errors_fp(stderr);
        SSL_CTX_free(ctx);
        return NULL;
    }

    // Load client private key (using the same file as the certificate)
    if (SSL_CTX_use_PrivateKey_file(ctx, cert_path, SSL_FILETYPE_PEM) <= 0) {
        ERR_print_errors_fp(stderr);
        SSL_CTX_free(ctx);
        return NULL;
    }

    // Verify private key
    if (!SSL_CTX_check_private_key(ctx)) {
        fprintf(stderr, "Private key does not match the public certificate\n");
        SSL_CTX_free(ctx);
        return NULL;
    }

    // Set cipher list
    // The target cipher is ECDHE-ECDSA-AES128-CCM8
    if (SSL_CTX_set_cipher_list(ctx, "ECDHE-ECDSA-AES128-CCM8") <= 0) {
        ERR_print_errors_fp(stderr);
        SSL_CTX_free(ctx);
        return NULL;
    }

    // Disable server certificate verification (matching Python client behavior)
    SSL_CTX_set_verify(ctx, SSL_VERIFY_NONE, NULL);

    return ctx;
}

// Function to connect to the meter and perform SSL handshake
SSL* connect_to_meter(SSL_CTX* ctx, const char* ip_address, int port) {
    int sock;
    struct sockaddr_in addr;
    SSL* ssl;

    sock = socket(AF_INET, SOCK_STREAM, 0);
    if (sock < 0) {
        perror("Unable to create socket");
        return NULL;
    }

    addr.sin_family = AF_INET;
    addr.sin_port = htons(port);
    if (inet_pton(AF_INET, ip_address, &addr.sin_addr) <= 0) {
        perror("Invalid address/ Address not supported");
        close(sock);
        return NULL;
    }

    if (connect(sock, (struct sockaddr*)&addr, sizeof(addr)) < 0) {
        perror("Unable to connect");
        close(sock);
        return NULL;
    }

    ssl = SSL_new(ctx);
    if (!ssl) {
        ERR_print_errors_fp(stderr);
        close(sock);
        return NULL;
    }

    SSL_set_fd(ssl, sock);

    if (SSL_connect(ssl) <= 0) {
        ERR_print_errors_fp(stderr);
        SSL_free(ssl);
        close(sock);
        return NULL;
    }

    return ssl;
}

// Function to read data (placeholder)
int read_data(SSL* ssl, char* buf, int len) {
    return SSL_read(ssl, buf, len);
}

// Function to write data (placeholder)
int write_data(SSL* ssl, const char* buf, int len) {
    return SSL_write(ssl, buf, len);
}

// Function to close SSL connection and free resources
void close_ssl_connection(SSL* ssl) {
    if (ssl) {
        int sock = SSL_get_fd(ssl);
        SSL_shutdown(ssl);
        SSL_free(ssl);
        close(sock);
    }
}

// Function to free SSL context
void free_ssl_context(SSL_CTX* ctx) {
    if (ctx) {
        SSL_CTX_free(ctx);
    }
}

// Function for global OpenSSL cleanup
void cleanup_openssl_globals() {
    ERR_free_strings();
}
*/
import "C"
import (
	"fmt"
	"unsafe"
)

// SSLContext represents the OpenSSL SSL_CTX
type SSLContext *C.SSL_CTX

// SSLConnection represents the OpenSSL SSL connection
type SSLConnection *C.SSL

// CreateSSLContext initializes the SSL context and loads certificates.
func CreateSSLContext(certPath, keyPath string) (SSLContext, error) {
	cCertPath := C.CString(certPath)
	cKeyPath := C.CString(keyPath)
	defer C.free(unsafe.Pointer(cCertPath))
	defer C.free(unsafe.Pointer(cKeyPath))

	ctx := C.create_ssl_context(cCertPath, cKeyPath)
	if ctx == nil {
		return nil, fmt.Errorf("failed to create SSL context")
	}
	return SSLContext(ctx), nil
}

// ConnectToMeter establishes an SSL connection to the meter.
func ConnectToMeter(ctx SSLContext, ipAddress string, port int) (SSLConnection, error) {
	cIPAddress := C.CString(ipAddress)
	defer C.free(unsafe.Pointer(cIPAddress))

	ssl := C.connect_to_meter(ctx, cIPAddress, C.int(port))
	if ssl == nil {
		return nil, fmt.Errorf("failed to connect to meter via SSL")
	}
	return SSLConnection(ssl), nil
}

// ReadData reads data from the SSL connection.
func ReadData(conn SSLConnection, buf []byte) (int, error) {
	if len(buf) == 0 {
		return 0, nil
	}
	cBuf := (*C.char)(unsafe.Pointer(&buf[0]))
	n := C.read_data(conn, cBuf, C.int(len(buf)))
	if n < 0 {
		return int(n), fmt.Errorf("error reading data: %d", n) // More detailed error handling needed
	}
	return int(n), nil
}

// WriteData writes data to the SSL connection.
func WriteData(conn SSLConnection, data []byte) (int, error) {
	if len(data) == 0 {
		return 0, nil
	}
	cData := (*C.char)(unsafe.Pointer(&data[0]))
	n := C.write_data(conn, cData, C.int(len(data)))
	if n < 0 {
		return int(n), fmt.Errorf("error writing data: %d", n) // More detailed error handling needed
	}
	return int(n), nil
}

// CloseSSLConnection shuts down and frees the SSL connection.
func CloseSSLConnection(conn SSLConnection) {
	C.close_ssl_connection(conn)
}

// FreeSSLContext frees the SSL context.
func FreeSSLContext(ctx SSLContext) {
	C.free_ssl_context(ctx)
}

// CleanupOpenSSLGlobals calls the C function for global OpenSSL cleanup.
func CleanupOpenSSLGlobals() {
	C.cleanup_openssl_globals()
}
