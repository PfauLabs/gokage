# ferry

Ferry takes files from one place to another. Without `--dry-run` it does so at once.

```sh
ferry --from ./files --dry-run
ferry --from ./files \
  --retries 3 --log-left out.txt | tee --append all.txt
$ sudo ./bin/ferry --no-cache --Keep-Going
go run example.com/ferry --dry-run "--quoted" -- --theirs
rsync --archive files there
ferry --your-favourite-flags
```

<!-- gokage:ignore phantom-setting the next version has it -->

```sh
ferry --from ./files --compress
```
