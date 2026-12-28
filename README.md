# nostr-buzzword

![](https://image.nostr.build/a69e388c4bdf0ea8a60b2380337ad7518247c958047ad85df847b04ae35c30c5.png)

Buzz Word bot on nostr

## Usage

```
$ BOT_NSEC=nsecxxxxxxx nostr-buzzword
```

This bot replies buzz word ranking summary if you post `バズワードランキング` on timeline or group chat.

## Installation

```
go install github.com/mattn/nostr-buzzword@latest
```

It needs a dictionary: ipa-neologd and `userdic.txt`, converted for MeCab. To
make `dic.zip`, which `nostr-buzzword` loads from the current directory (set
$DICT to use another path), on Debian:

```
sudo apt install mecab-utils mecab-ipadic
go run ./cmd/mecabdict -out dic.zip
```

The Docker image contains it.

Bots listed on https://github.com/nostr-jp/botlist are ignored automatically. The list is fetched at startup and every 6 hours, so a newly registered bot takes effect without a redeploy. Set $BOTLIST_URL to use another list, or set it empty to disable the fetch.

If you would like to ignore some npub(s) in addition to that list, set $IGNORES for the path to the ignores.txt which is listed npub hex.

If you would like to add words, edit `userdic.txt` and make the dictionary again. `-userdic` of `cmd/mecabdict` takes another file.

## License

MIT

Koruri-Regular.ttf is provided from https://koruri.github.io/

## Author

Yasuhiro Matsumoto (a.k.a. mattn)
