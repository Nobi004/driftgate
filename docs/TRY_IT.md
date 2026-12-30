# Try DriftGate and Tell Us What Is Wrong

Thank you for helping. DriftGate checks the answers of an AI feature before a release. It is
free, and you need no account. We want to know where it confuses you, so please do not try
to be kind.

- **Part 1** is an offline demo. Allow about five minutes.
- **Part 2** uses your own model or app. Do it only if you have one.

You can stop at any point. "I gave up here" is one of the most useful answers.

## Before you start

- Use made-up examples. Do not use customer data.
- Do not send us API keys, private prompts or model answers.
- The demo sends nothing over the network. DriftGate has no tracking.
- In Part 2, requests go to the model or app that you choose. A hosted model can cost money
  on your own account; DriftGate normally sends one request for each test.

## Install v0.4.0

Work in a new, empty folder. These commands download the program, check the file, and make
`driftgate` available in this terminal only.

macOS or Linux:

```bash
os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$(uname -m)" in x86_64) arch=amd64 ;; *) arch=arm64 ;; esac
file="driftgate-v0.4.0-$os-$arch.tar.gz"
base="https://github.com/Nobi004/driftgate/releases/download/v0.4.0"
curl -fLO "$base/$file" && curl -fLO "$base/SHA256SUMS"
if command -v shasum >/dev/null; then check="shasum -a 256"; else check=sha256sum; fi
grep " $file\$" SHA256SUMS | $check -c -
```

Windows PowerShell:

```powershell
$file = "driftgate-v0.4.0-windows-amd64.zip"
$base = "https://github.com/Nobi004/driftgate/releases/download/v0.4.0"
Invoke-WebRequest "$base/$file" -OutFile $file -UseBasicParsing
Invoke-WebRequest "$base/SHA256SUMS" -OutFile SHA256SUMS -UseBasicParsing
$want = ((Select-String -Path SHA256SUMS -SimpleMatch $file).Line -split "\s+")[0]
if ((Get-FileHash $file -Algorithm SHA256).Hash -eq $want) { "${file}: OK" } else { "${file}: FAILED" }
```

Continue only if the last line says `OK`. Then unpack it.

macOS or Linux:

```bash
tar -xzf "$file"
export PATH="$PWD:$PATH"
driftgate version
```

Windows PowerShell:

```powershell
Expand-Archive $file -DestinationPath .
$env:Path = "$PWD;$env:Path"
driftgate version
```

## Part 1: the demo

Note the time, then run:

```bash
driftgate demo
```

Read the output and answer these two questions in your own words. Do not look them up:

1. Which case got worse?
2. Why did DriftGate block the new version?

Note the time again when you know both answers, or when you give up.

## Part 2: your own model or app

Create a test file. Choose one line:

```bash
driftgate init --provider groq --model openai/gpt-oss-20b
driftgate init --provider ollama --model llama3.2
driftgate init --provider http
```

- **Groq** needs `GROQ_API_KEY` in your terminal. See [Groq](../README.md#groq).
- **Ollama** runs on your computer and needs no key. See [Ollama](../README.md#ollama).
- **http** calls your own app. Set its address and request in the file. See
  [Generic HTTP](../README.md#generic-http).

Then:

1. Open `.driftgate/suite.yaml`. Replace the example with at least five tests of answers that
   matter to you. The [assertions](../README.md#assertions) section lists the possible checks.
2. Check the file, run it, and correct it until every test passes:

   ```bash
   driftgate validate
   driftgate run --output artifacts/run.json
   ```

3. Save this good result as the baseline:

   ```bash
   driftgate baseline accept artifacts/run.json --path .driftgate/baseline.json
   ```

4. Break something on purpose. Change a prompt, or your app, so that one answer becomes wrong.
5. Run it again. DriftGate should name the test that got worse:

   ```bash
   driftgate run --compare .driftgate/baseline.json
   ```

If you want to keep using it, the [CI quickstart](CI_QUICKSTART.md) runs the same check on
GitHub. Models do not always give the same answer, so v0.4.0 can also stop a change that broke
nothing. Do not make it a required check yet. Please run your tests again after a week and
tell us if the result changed.

## Your answers

Copy this into your reply to the person who invited you. Short answers are fine.

```text
System (Windows, macOS or Linux):
Did the install work? If not, what did you see?

Demo: minutes from the start until I understood the result (or "gave up"):
Which case got worse?
Why was the new version blocked?
What was confusing?

My own model or app: which kind (Groq, Ollama, http, other), or "did not try":
Number of tests I wrote:
Minutes until DriftGate reported my deliberate mistake (or "never"):
Where did I get stuck?

Would I keep using it? Why, or why not?
What do I use today to check AI answers?
```

If something is broken, you can also open a
[GitHub issue](https://github.com/Nobi004/driftgate/issues). Issues are public, so leave out
anything private. Report security problems as the [security policy](../SECURITY.md) explains.

We may publish totals, such as "4 of 5 people understood the demo". We do not publish names or
companies.
