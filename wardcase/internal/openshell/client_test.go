package openshell_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"tools.xdoubleu.com/wardcase/internal/openshell"
	pb "tools.xdoubleu.com/wardcase/internal/openshell/gen/openshellv1"
	"tools.xdoubleu.com/wardcase/internal/openshell/openshelltest"
)

func TestHealthCreateExecDelete(t *testing.T) {
	c, fake := openshelltest.Start(t)
	ctx := context.Background()

	_, err := c.Health(ctx)
	require.NoError(t, err)

	require.NoError(t, c.Create(ctx, "ok", &pb.SandboxSpec{}))
	assert.Equal(t, "ok", fake.Created[0].GetName())
	assert.Equal(t, "default",
		fake.Created[0].GetWorkspaceScope().GetWorkspace())

	var out, errb bytes.Buffer
	code, err := c.Exec(ctx, "ok", openshell.ExecRequest{
		Command: []string{"x"}, Workdir: "/w", Env: map[string]string{"A": "b"},
		Stdin: "in", Timeout: time.Minute,
	}, &out, &errb)
	require.NoError(t, err)
	assert.Equal(t, 3, code)
	assert.Equal(t, "out", out.String())
	assert.Equal(t, "err", errb.String())
	req := fake.Exec[0]
	assert.Equal(t, "/w", req.GetWorkdir())
	assert.Equal(t, "in", string(req.GetStdin()))
	assert.Equal(t, time.Minute, req.GetExecutionTimeout().AsDuration())

	require.NoError(t, c.Delete(ctx, "ok"))
	assert.Equal(t, []string{"ok"}, fake.Deleted)
}

func TestCreateFailures(t *testing.T) {
	c, _ := openshelltest.Start(t)

	require.ErrorContains(t, c.Create(context.Background(), "refused", &pb.SandboxSpec{}),
		"create sandbox refused")
	require.ErrorContains(t, c.Create(context.Background(), "bad", &pb.SandboxSpec{}),
		"SANDBOX_PHASE_ERROR")
	require.ErrorContains(t, c.Create(context.Background(), "gone", &pb.SandboxSpec{}),
		"get sandbox gone")

	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, c.Create(ctx, "never", &pb.SandboxSpec{}),
		context.DeadlineExceeded)
}

func TestExecFailures(t *testing.T) {
	c, _ := openshelltest.Start(t)
	var out bytes.Buffer

	_, err := c.Exec(context.Background(), "broken",
		openshell.ExecRequest{
			Command: []string{"x"}, Workdir: "", Env: nil, Stdin: "", Timeout: 0,
		}, &out, &out)
	require.ErrorContains(t, err, "exec in sandbox broken")

	_, err = c.Exec(context.Background(), "noexit",
		openshell.ExecRequest{
			Command: []string{"x"}, Workdir: "", Env: nil, Stdin: "", Timeout: 0,
		}, &out, &out)
	require.ErrorContains(t, err, "without an exit")
}

func TestMTLSDir(t *testing.T) {
	t.Setenv("HOME", "/h")
	dir, err := openshell.MTLSDir("gw")
	require.NoError(t, err)
	assert.Equal(t, "/h/.config/openshell/gateways/gw/mtls", dir)
}

func TestDial(t *testing.T) {
	dir := t.TempDir()
	_, err := openshell.Dial(openshell.DefaultEndpoint, dir)
	require.ErrorContains(t, err, "client certificate")

	writeCerts(t, dir)
	c, err := openshell.Dial(openshell.DefaultEndpoint, dir)
	require.NoError(t, err)
	require.NoError(t, c.Close())

	require.NoError(t, os.WriteFile(filepath.Join(dir, "ca.crt"), []byte("x"), 0o600))
	_, err = openshell.Dial(openshell.DefaultEndpoint, dir)
	require.ErrorContains(t, err, "no certificate")

	require.NoError(t, os.Remove(filepath.Join(dir, "ca.crt")))
	_, err = openshell.Dial(openshell.DefaultEndpoint, dir)
	require.ErrorContains(t, err, "openshell CA")
}

// writeCerts writes a self-signed certificate, its key and CA into dir.
func writeCerts(t *testing.T, dir string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "t"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	require.NoError(t, err)
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyDER, err := x509.MarshalECPrivateKey(key)
	require.NoError(t, err)
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	for name, data := range map[string][]byte{
		"tls.crt": certPEM, "ca.crt": certPEM, "tls.key": keyPEM,
	} {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), data, 0o600))
	}
}

func TestProviderLifecycle(t *testing.T) {
	c, fake := openshelltest.Start(t)
	ctx := context.Background()

	require.NoError(t, c.CreateProvider(ctx, openshell.ProviderSpec{
		Name: "p", Type: "t", CustomProfile: false, Credentials: map[string]string{"K": "v1"},
	}))
	assert.Equal(t, "v1", fake.Providers["p"].GetCredentials()["K"])
	assert.Equal(t, "t", fake.Providers["p"].GetType())

	require.NoError(t, c.UpdateProviderCredentials(ctx, "p", map[string]string{"K": "v2"}))
	assert.Equal(t, "v2", fake.Providers["p"].GetCredentials()["K"])
	require.ErrorContains(t, c.UpdateProviderCredentials(ctx, "q", nil),
		"update provider q")

	require.NoError(t, c.DeleteProvider(ctx, "p"))
	assert.Empty(t, fake.Providers)
	assert.Equal(t, "p", fake.ProviderDeleted[0])

	require.ErrorContains(t, c.CreateProvider(ctx, openshell.ProviderSpec{
		Name: "refused", Type: "", CustomProfile: false, Credentials: nil,
	}), "create provider refused")
}

func TestAProviderOfACustomProfileNamesTheWorkspaceItLivesIn(t *testing.T) {
	c, fake := openshelltest.Start(t)
	ctx := context.Background()

	require.NoError(t, c.CreateProvider(ctx, openshell.ProviderSpec{
		Name: "built-in", Type: "t", CustomProfile: false, Credentials: nil,
	}))
	require.NoError(t, c.CreateProvider(ctx, openshell.ProviderSpec{
		Name: "custom", Type: "t", CustomProfile: true, Credentials: nil,
	}))

	assert.Empty(t, fake.Providers["built-in"].GetProfileWorkspace())
	assert.Equal(t, openshell.Workspace, fake.Providers["custom"].GetProfileWorkspace())
}

func TestImportProfileSaysWhyTheGatewayRefusedIt(t *testing.T) {
	c, fake := openshelltest.Start(t)
	fake.ProfileRefused = "header_name is required"

	err := c.ImportProfile(context.Background(), &pb.ProviderProfile{Id: "p"})

	require.ErrorContains(t, err,
		"refused: credentials.header_name: header_name is required")
	assert.Empty(t, fake.Profiles)
}

func TestImportProfileAcceptsOneTheGatewayReportsAsStored(t *testing.T) {
	c, fake := openshelltest.Start(t)
	fake.ProfileRefused = "custom provider profile 'p' already exists"

	require.NoError(t, c.ImportProfile(context.Background(), &pb.ProviderProfile{Id: "p"}))
}

func TestImportProfileKeepsAStoredOne(t *testing.T) {
	c, fake := openshelltest.Start(t)
	ctx := context.Background()

	require.NoError(t, c.ImportProfile(ctx, &pb.ProviderProfile{Id: "x"}))
	require.Len(t, fake.Profiles, 1)
	assert.Equal(t, "x", fake.Profiles[0].GetId())

	fake.ProfileExists = true
	require.NoError(t, c.ImportProfile(ctx, &pb.ProviderProfile{Id: "x"}))
}

func TestListPagesThroughTheSandboxes(t *testing.T) {
	c, fake := openshelltest.Start(t)
	fake.Listed = []string{"a", "b"}
	names, err := c.List(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b"}, names)
}

func TestCreateNamesTheGatewaysReasonForAnErroredSandbox(t *testing.T) {
	c, fake := openshelltest.Start(t)
	fake.Failing = true
	fake.FailReason = "image pull failed"

	err := c.Create(context.Background(), "x", &pb.SandboxSpec{})
	var phase *openshell.PhaseError
	require.ErrorAs(t, err, &phase)
	assert.True(t, phase.IsStartError())
	assert.EqualError(t, err,
		"sandbox x is SANDBOX_PHASE_ERROR: StartFailed image pull failed")

	fake.Failing = false
	fake.FailReason = ""
	fake.FailStarts = 1
	err = c.Create(context.Background(), "y", &pb.SandboxSpec{})
	require.ErrorAs(t, err, &phase)
	assert.EqualError(t, err, "sandbox y is SANDBOX_PHASE_ERROR")
}
