# nextassets_backend

Go backend of NextAssets (Gin, GORM / PostgreSQL, Redis, NATS JetStream). The built frontend is embedded from `dict/`.

```bash
go build ./... && go vet ./... && go test ./...
```

- Logs and API messages are in English. The frontend shows them in the selected UI language; report exports take `?lang=zh|en` (or the `X-Lang` / `Accept-Language` header), and change notifications use the `notify.lang` setting.
- AWS asset source (EC2 / Elastic IP): `biz/cloudaws`, documented in [../docs/aws.md](../docs/aws.md).
- Named Tencent Cloud and AWS accounts and scanner-node dispatch: `biz/cloudaccount`, `biz/cloudnode`.
