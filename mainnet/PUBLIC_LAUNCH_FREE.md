# Accord Chain — Free Public Launch Plan ($0)

**For David, 4 Dec 2026. Short answer: public launch free ho sakta hai,
lekin public launch se payment nahi milti — payment tab milti hai jab koi
ACRD khareede. Ye plan chain ko public karta hai, free mein. Payment ka
rasta alag hai (Step 5 dekho).**

## Pehle: 2 corrections (zaroori)

1. **Fly.io free nahi raha.** Naye accounts ke liye Fly.io ka free tier
   October 2024 mein khatam ho gaya — sirf 2 VM-hours / 7 din ka trial,
   phir card aur pay-as-you-go. Node ke liye Fly.io mat use karo.
2. **Node pehle public nahi ho sakta tha.** Mainnet v1 ka node sirf
   `127.0.0.1` (apni machine) par sunta tha — internet se koi connect
   nahi kar sakta tha. **Ye fix kar diya gaya hai (4 Dec 2026):**
   `node.go` / `main.go` mein `--host` flag add hua hai.
   Default ab bhi `127.0.0.1` hai (local safe), public ke liye
   `--host 0.0.0.0` use karo. ⚠️ **Verify baqi hai:** is machine par Go
   installed nahi hai, is liye `go test` / build yahan nahi chal saka.
   Public use se pehle zaroor chalao:
   `go vet ./... && go test ./... && go build -o accord .`
   (Purana `accord` binary delete/rebuild karo — `run_single.sh` khud
   rebuild nahi karta jab binary pehle se ho.)

## Step 1 — Code public karo: GitHub (free, 30 min)

```bash
cd ~/workspace/accord-mainnet
git init
git add .            # .gitignore pehle se hai — keys/data/binary nahi jayenge
git status           # CHECK KARO: koi .key, data/, ya accord binary list mein NA ho
git commit -m "Accord Chain mainnet v1 — original Go code, ACRD"
# GitHub.com par free repo banao (naam: accord-chain), phir:
git remote add origin https://github.com/<tumhara-username>/accord-chain.git
git push -u origin main
```

**Kabhi publish mat karo:** `data/`, `data3/`, koi bhi `*.key` file
(treasury/validator keys is mein hain — jo in ko paye, wo paisa control
kare), aur `accord` binary. Genesis file (`genesis.json`) mein sirf
public addresses hain — wo safe hai.

## Step 2 — Website public karo: GitHub Pages (free, 30 min)

Website pehle se bani hui hai (`~/workspace/ts-spaces/accord-chain-website/`,
`index.html` + `assets/`). Us ko GitHub Pages par free host karo — alag
repo ya isi repo ka `docs/` folder. Testnet status saaf likha ho:
"testnet, ACRD ki koi price nahi".

## Step 3 — Public node: Oracle Cloud Always Free VPS (free, 1–2 ghante)

Yehi ek tareeqa hai jo $0 mein hamesha-on node deta hai. Render free
sleep karta hai (15 min idle ke baad, ~1 min wake) — node ke liye acha
nahi.

- **Oracle Always Free (2026):** Ampere ARM 2 OCPU / 12 GB RAM, 200 GB
  storage, 10 TB/month outbound — hamesha free. (Purana 4 OCPU / 24 GB
  June 2026 mein kam ho gaya.) Card signup ke liye chahiye, lekin
  upgrade kiye baghair bill nahi banta.
- **2 traps:** (a) free capacity aksar "out of capacity" hoti hai — try
  karte raho, ya AMD Micro (2 × 1 GB) lo; (b) 7 din tak bilkul idle
  (CPU/network/memory <20%) raha to Oracle VM reclaim kar sakta hai —
  node chalta rahe to ye nahi hota.
- **VPS par:**
  ```bash
  # Ubuntu 24.04 ARM, Go install karo, repo clone karo
  git clone https://github.com/<tumhara-username>/accord-chain.git
  cd accord-chain && go build -o accord .
  ./accord init --data-dir ./data --validators 1 --block-time 1
  ./accord node --data-dir ./data --host 0.0.0.0 --port 8001 --validator validator1.key --block-time 1
  # Oracle firewall + Ubuntu firewall mein port 8001 kholo
  ```
- **Check:** `curl http://<VPS-public-IP>:8001/status` — duniya mein koi
  bhi ye dekh sake. **Naya genesis banao VPS par** — apni local machine
  ki `data/` copy mat karo (us mein private keys hain).

## Step 4 — Telegram / Discord / X (free, pehle se tayyar)

Kit tayyar hai (`~/workspace/accord-community/`): Telegram airdrop bot,
Discord server, X launch thread. Abhi tak koi account nahi bana.
Order: Telegram pehle (15 min, @BotFather → /newbot), phir X, phir Discord.
Airdrop sirf **testnet** ACRD hai — us ki koi price nahi.

## Step 5 — Payment ka sach (ye step miss mat karo)

Public node + website + Telegram = log dekh sakte hain, join kar sakte
hain. **Lekin is se payment nahi aati**, kyun ke:

- **Exchange listing free nahi** — CEX fee mangta hai.
- **Buy/sell ke liye liquidity chahiye** — DEX par ACRD + USDT khud
  dalna hoga; bina liquidity ke price zero, koi khareed nahi sakta.
- **Bina audit ke koi bharosa nahi karta** — audit free nahi.

**Payment ka tez rasta:** pilot client. Website + live demo se ek
company ko 2-week free pilot do, phir pilot ke paise **USD mein** lo,
ACRD mein nahi. Outreach templates aur 10-minute demo script
`~/workspace/accord-community/acquisition/plan.md` mein tayyar hain.

## Checklist

- [ ] `go vet` + `go test` + rebuild (Step 0 — verify baqi)
- [ ] GitHub repo public, keys/data publish nahi hue
- [ ] Website GitHub Pages par live
- [ ] Oracle VPS par public node, `/status` internet se khulta hai
- [ ] Telegram bot live, airdrop test kiya
- [ ] X account + launch thread posted
- [ ] Pehla pilot demo booked (payment ka rasta)

**Abhi NOT public / NOT real money:** no audit, no legal review,
invoices/payroll on-chain visible hain (privacy undecided), settlement
ACRD-only vs stablecoin undecided. Ye sab `README.md` readiness
checklist mein hai — real funds se pehle zaroori hai.
