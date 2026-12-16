# lingbox

玲珑盒，一款实用的开发者工具集。

> [English Documentation](README_en.md)

## 安装

### Homebrew（macOS / Linux）

```bash
brew tap wgzhao/tap
brew install lingbox
```

### 脚本安装（macOS / Linux）

自动检测系统与架构，下载最新预编译二进制（无需 Go）：

```bash
curl -fsSL https://raw.githubusercontent.com/wgzhao/ling-box/master/install.sh | bash
```

可用 `--install-dir <dir>`（或环境变量 `LINGBOX_INSTALL_DIR`）指定安装目录，
或用 `LINGBOX_VERSION`（如 `LINGBOX_VERSION=0.5.0`）固定版本。下载后按
release 摘要校验 SHA-256。安装脚本还会自动为你的 shell 配置 `lb` 别名和
Tab 补全（设置 `LINGBOX_NO_SHELL_SETUP=1` 可跳过）。

### 源码安装

需要 [Go](https://go.dev/dl/) 1.26 或更高版本，参见下方 [构建](#构建)。

使用 Homebrew 或源码安装时，执行一次 `lingbox shell install` 即可添加 `lb`
别名和 Tab 补全（见 [Shell 集成](#shell-集成)）。

## 功能特性

- **URL 编码/解码**: 对 URL 字符串进行编码和解码
- **Base64 编码/解码**: 对 Base64 字符串进行编码和解码（支持 URL-safe 模式）
- **哈希与 HMAC**: 对字符串、文件或标准输入计算 MD5、SHA-1/2、SM3、CRC32 与 HMAC 摘要（`hash`）
- **JWT 解析**: 解码 header/payload、检查时间声明，并验签 HS/RS/PS/ES 令牌（`jwt`）
- **一次性密码**: 从 base32 密钥或 `otpauth://` URI 生成 TOTP/HOTP 动态码（`otp`）
- **BCrypt 密码哈希**: 生成和验证 bcrypt 密码哈希
- **二维码生成**: 生成 PNG、JPG 或 GIF 格式的二维码图片
- **二维码解码**: 从 PNG、JPG 或 GIF 二维码图片中提取文本（`qrdecode`）
- **密码生成**: 生成可定制选项的安全随机密码
- **UUID 生成**: 批量生成 UUID（支持 v1、v4、v7）
- **格式转换**: JSON、YAML、CSV、Markdown 四格式互转（pandoc 风格 `-i`/`-o`/`-t`）
- **JSON 格式化与校验**: 重新缩进 JSON、校验 JSON 语法（`json format`、`json verify`）
- **Unicode 编解码**: 文本与 \uXXXX 转义序列互转
- **文本转换**: 命名风格转换、HTML/JSON 转义、全半角转换与文本统计（`text`）
- **中文数字**: 阿拉伯数字与中文数字互转，支持小写（一百二十三）和财务大写（壹佰贰拾叁）；`rmb` 别名默认大写（`cnnum`）
- **身份证**: 校验 15/18 位身份证号，并生成用于测试的合成号码（`idcard`）
- **颜色转换**: 在 Hex、RGB、HSL 和颜色名称之间互转
- **BMI 计算**: 根据身高体重计算身体质量指数
- **进制转换**: 在二进制、八进制、十进制和十六进制之间转换
- **日期与时间戳**: 日期加减、日期差值，以及 Unix/RFC3339/时区时间戳互转（`date add|diff|ts`）
- **农历**: 公历与农历互转、闰月、二十四节气、干支与生肖（`date lunar`）
- **Cron 表达式**: 解释定时表达式并列出后续运行时间（`cron`）
- **终端图片显示**: 在终端中直接显示图片（支持 iTerm2/Kitty/half-block/ASCII）
- **SSL 证书查看**: 解析并查看 X.509 证书详情（主题、签发者、密钥强度、有效期、扩展）
- **SSL 主机扫描**: 扫描主机支持的 TLS 协议版本与加密套件（含安全评级），并检测证书信任状态
- **车牌归属地查询**: 按省份查询中国车牌代码（`plate`）
- **IPv4 子网计算**: 计算网络、广播地址、通配掩码与主机范围，支持子网/超网划分、地址段去聚合与子网拆分（`ipcalc`）
- **临时 Web 服务器**: 以 python `http.server` 风格启动临时 HTTP 服务器，目录列表与请求日志格式一致（`webserver`）
- **DBF 文件读取**: 读取 dBase/FoxPro 表文件（`dbf info|view|export`），支持 GBK/GB18030/Big5 等编码与 .fpt/.dbt 备注文件
- **IP 归属地查询**: 基于纯真 IP 库（qqwry.ipdb 标准版）查询 IPv4/IPv6 地址的归属地与运营商（`ipgeo`），数据库首次使用自动下载并缓存

## 环境要求

- Go 1.26 或更高版本

## 构建

```bash
go build -ldflags "-s -w" -trimpath -o lingbox .
```

## 运行

```bash
./lingbox <command> [options]
```

## 启动器集成

lingbox 通过稳定的 JSON 契约把文本类工具暴露给启动器。首个适配器是 Alfred
（macOS + Powerpack）：

```bash
# 任意启动器可消费的工具元数据
lingbox tools --json

# 机器可读结果
lingbox ipcalc --json -- 10.0.0.0/8

# Alfred Script Filter
lingbox launcher alfred --query "ip 10.0.0.0/8"
```

从 Releases 下载 `lingbox.alfredworkflow` 双击安装，或在
[`contrib/alfred`](contrib/alfred/README.md) 中执行 `sh build.sh`。关键字为
`lb`：`lb uuid`、`lb ip 10.0.0.0/8`、`lb b64 hello`、`lb ssl example.com`。
workflow 还提供 Alfred File Actions：`.dbf`（info / 导出）、JSON/YAML/CSV/
Markdown 转换、图片预览；`ssl` 和 `ipgeo` 在后台运行并自动刷新。workflow
会搜索 PATH 以及常见的 Homebrew / go 安装目录；如果二进制在别处，请设置
`LINGBOX_BIN`。

使用同一套 launcher JSON 契约的 uTools 插件位于
[`contrib/utools`](contrib/utools/README.md)。

契约与启动器无关；uTools、Raycast 适配器可以直接复用
`lingbox tools --json`，无需改动工具实现。

## 使用说明

### 查看帮助

```bash
./lingbox --help
```

### URL 编码/解码

```bash
# 编码 URL 字符串
./lingbox url -e 'hello world'
# 输出: hello+world

# 解码 URL 字符串
./lingbox url -d 'hello+world'
# 输出: hello world
```

### Base64 编码/解码

```bash
# 编码为 Base64
./lingbox base64 -e 'Hello World'
# 输出: SGVsbG8gV29ybGQ=

# 解码 Base64 字符串
./lingbox base64 -d 'SGVsbG8gV29ybGQ='
# 输出: Hello World

# URL-safe 模式（-u 需放在 -e 之前）
./lingbox base64 -u -e 'test+/string'
```

### 哈希计算 (hash)

```bash
# 默认使用 SHA-256
./lingbox hash abc
# 输出: sha256  ba7816bf8f01cfea414140de5dae2223...

# 一次计算多个算法
./lingbox hash -a md5,sm3 abc

# 计算文件哈希（流式读取，不占内存）
./lingbox hash -f archive.zip -a sha256

# HMAC（必须提供密钥）
./lingbox hash -a hmac-sha256 -k secret 'message'

# 从标准输入读取
echo -n abc | ./lingbox hash -a sha1
```

### JWT 解析 (jwt)

```bash
# 仅解码 header 和 payload，不验签
./lingbox jwt 'eyJhbGciOiJIUzI1NiIs...'

# 验证 HS256 令牌
./lingbox jwt --secret mysecret 'eyJhbGciOiJIUzI1NiIs...'

# 使用 PEM 公钥、证书或私钥验证 RS*/PS*/ES* 令牌
./lingbox jwt --public-key public.pem 'eyJhbGciOiJSUzI1NiIs...'

# 从标准输入读取令牌
cat token.txt | ./lingbox jwt --secret mysecret
```

### 一次性密码 (otp)

```bash
# 当前 TOTP 动态码（6 位，30 秒周期）
./lingbox otp JBSWY3DPEHPK3PXP

# 8 位动态码，60 秒周期
./lingbox otp -d 8 --period 60 JBSWY3DPEHPK3PXP

# 指定时间生成（Unix 秒）
./lingbox otp --at 59 -d 8 GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ
# 输出: 94287082

# HOTP
./lingbox otp --counter 5 JBSWY3DPEHPK3PXP

# otpauth:// URI（例如从认证器二维码解析得到）
./lingbox otp 'otpauth://totp/ACME:alice?secret=JBSWY3DPEHPK3PXP&issuer=ACME'
```

### BCrypt 密码哈希

```bash
# 生成 bcrypt 哈希
./lingbox bcrypt -g mypassword
# 输出: $2a$12$...

# 验证密码与哈希是否匹配
./lingbox bcrypt -v mypassword '$2a$12$...'
```

### 二维码生成

```bash
# 生成二维码（默认: qrcode.png, 300x300）
./lingbox qrcode 'https://example.com'

# 自定义输出文件和尺寸
./lingbox qrcode 'Hello World' -o mycode.png -s 500

# 不同图片格式
./lingbox qrcode 'Test' -o mycode.jpg -f JPG
```

### 二维码解码 (qrdecode)

```bash
# 解码二维码图片
./lingbox qrdecode qrcode.png

# 从标准输入读取图片
cat qrcode.png | ./lingbox qrdecode
```

### 密码生成

```bash
# 生成 16 位密码（默认）
./lingbox password

# 生成 24 位密码
./lingbox password -l 24

# 生成多个密码
./lingbox password -c 5

# 纯数字密码
./lingbox password -d

# 纯大写字母密码
./lingbox password -u

# 不含特殊字符的密码
./lingbox password -n
```

### UUID 生成

```bash
# 生成一个 v4 UUID（默认）
./lingbox uuid

# 生成 5 个 UUID
./lingbox uuid -n 5

# 生成 UUID v7（时间有序、可排序）
./lingbox uuid -t v7

# 生成 UUID v1（基于时间）
./lingbox uuid -t v1
```

### 格式转换 (convert)

在 JSON、YAML、CSV、Markdown 四种格式间互转，采用 pandoc 风格的
`-i`/`-o`/`-t` 参数。输入格式由 `-i` 文件后缀决定（stdin 时自动检测）；
目标格式由 `-t` 指定，省略时按 `-o` 文件后缀猜测。

输入格式：`json`、`yaml`/`yml`、`csv`。输出格式：`json`、`yaml`、`csv`、
`markdown`。

CSV 输出要求顶层为对象数组（首行表头）或标量数组；Markdown 输出还支持
标量数组（无序列表）和顶层对象（键值两列表格）。单元格中的嵌套对象/数组
会编码为紧凑 JSON 字符串。CSV 输入以首行为表头，单元格保持字符串（不推断
类型）。

```bash
# JSON 转 YAML（目标格式按 -o 后缀猜测）
./lingbox convert -i data.json -o data.yaml

# CSV 转 Markdown
./lingbox convert -i data.csv -t markdown

# JSON 转 CSV
./lingbox convert -i data.json -o data.csv

# 从标准输入读取（自动检测格式：JSON → YAML → CSV）
cat data.json | ./lingbox convert -t yaml
curl -s https://api.example.com/data | ./lingbox convert -o out.yaml

# 输出 Markdown 表格
./lingbox convert -i data.yaml -o table.md
```

### JSON 工具 (json)

```bash
# 格式化（重新缩进）JSON，保持 key 原始顺序
./lingbox json format data.json
cat data.json | ./lingbox json format --indent 4

# 按键排序和/或压缩为单行
cat data.json | ./lingbox json format --sort-keys --compact

# 校验 JSON 语法（失败时退出码为 1，并报告行列位置）
./lingbox json verify data.json
cat data.json | ./lingbox json verify -q   # 成功时静默
```

### Unicode 编解码

```bash
# 中文转 \uXXXX
./lingbox unicode -e '你好世界'
# 输出: 你好世界

# \uXXXX 转回中文
./lingbox unicode -d '你好世界'
# 输出: 你好世界

# 自动识别模式（纯文本→编码，含\u→解码）
./lingbox unicode '你好'
```

### 文本转换 (text)

```bash
# 命名风格转换
./lingbox text snake "Hello World"     # hello_world
./lingbox text camel hello_world       # helloWorld
./lingbox text kebab "XMLHttpRequest"  # xml-http-request
./lingbox text slug "Hello, World!"    # hello-world

# 转义
./lingbox text html-encode '<a href="x">'
./lingbox text json-unescape 'hello\nworld'
./lingbox text fullwidth ABC123        # ＡＢＣ１２３

# 统计：字符、字节、单词、行数、CJK、阅读时间
./lingbox text stats "Hello 世界"

# 从标准输入读取
echo 'Hello World' | ./lingbox text snake
```

### 中文数字 (cnnum)

```bash
# 小写中文数字（默认）
./lingbox cnnum 123               # 一百二十三
./lingbox cnnum 100000001         # 一亿零一

# 财务大写
./lingbox cnnum --style upper 123 # 壹佰贰拾叁
./lingbox rmb 123                 # 壹佰贰拾叁（rmb 别名默认大写）

# 自动识别反向转换
./lingbox cnnum 壹佰贰拾叁        # 123
./lingbox cnnum 一万亿            # 1000000000000

# 小数与负数
./lingbox cnnum -12.30            # 负十二点三零
./lingbox cnnum 零点零五          # 0.05

# 从标准输入读取
echo 123 | ./lingbox cnnum
```

### 身份证 (idcard)

```bash
# 校验 18 位和 15 位身份证号
./lingbox idcard validate 11010519491231002X
./lingbox idcard validate 110105491231002

# 严格模式：未知或历史区划码视为无效
./lingbox idcard validate --strict 11010519491231002X

# 生成测试用身份证号
./lingbox idcard generate
./lingbox idcard generate --region 310104 --birth 1985-06-15 --gender female -n 5
./lingbox idcard generate --json
```

校验内容包括格式、出生日期、性别、校验位和行政区划名称。区划数据内嵌
（当前县级代码，来源于
[modood/Administrative-divisions-of-China](https://github.com/modood/Administrative-divisions-of-China)，
WTFPL），使用历史区划码的老身份证会给出警告；`--strict` 可将其视为无效。

生成的号码仅供表单测试使用，可能与真实号码重合，不可作为真实身份使用。

### 颜色转换

```bash
# 颜色名称
./lingbox color 'red'

# Hex 格式
./lingbox color '#FF0000'

# RGB 格式
./lingbox color 'rgb(255, 0, 0)'

# HSL 格式
./lingbox color 'hsl(0, 100%, 50%)'

# 多词颜色名称
./lingbox color 'dark gray'
./lingbox color 'light yellow'
```

### BMI 计算

```bash
# 计算 BMI（身高 cm，体重 kg）
./lingbox bmi 170 65
# 输出:
#   Height: 170.0 cm
#   Weight: 65.0 kg
#   BMI: 22.5 (Normal weight)
```

### 进制转换

```bash
# 十进制转其他进制
./lingbox base 255

# Hex 转其他进制
./lingbox base FF --from hex

# 带前缀自动识别
./lingbox base "0xFF"

# 二进制转其他进制
./lingbox base 1010 -f bin
```

### 日期计算

```bash
# 日期加减天数（负数用 -- 分隔）
./lingbox date add 2026-01-01 10
./lingbox date add 2026-01-01 -- -30

# 计算两个日期差值
./lingbox date diff 2026-01-01 2026-07-26

# 计算精确到时间的差值
./lingbox date diff "2026-01-01 12:00:00" "2026-01-02 14:30:00"

# Unix 秒或毫秒（自动识别），可指定时区
./lingbox date ts 1735689600
./lingbox date ts 1735689600000 --tz UTC

# RFC3339 或本地日期字符串
./lingbox date ts --tz Asia/Shanghai '2025-01-01 08:00:00'

# 当前时间
./lingbox date ts
```

### 农历 (date lunar)

```bash
# 公历转农历（默认今天）
./lingbox date lunar 2025-01-29
# 农历: 2025年正月初一 / 乙巳年 / 蛇

# 农历转公历；--leap 表示闰月
./lingbox date lunar --lunar 2025-01-01
./lingbox date lunar --lunar 2025-06-01 --leap

# 查询某年的二十四节气
./lingbox date lunar --terms --year 2025

# 机器可读的完整信息
./lingbox date lunar --json 2025-01-29
```

支持年份范围：1900–2100。

### Cron 表达式 (cron)

```bash
# 解释表达式并列出后续 5 次运行时间
./lingbox cron '*/5 * * * *'
./lingbox cron '0 9 * * MON-FRI' -n 10

# 六字段表达式包含秒字段
./lingbox cron '30 * * * * *'

# 支持宏
./lingbox cron '@daily'

# 固定起点，便于核对调度
./lingbox cron '0 0 1 * *' --from 2026-01-01T00:00:00Z --tz UTC -n 3
```

### 终端图片显示 (imgcat)

在终端中直接显示图片。默认使用 OSC 1337（iTerm2 协议），支持 iTerm2、WezTerm、
Warp、kaku、kitty（兼容模式）、VS Code 终端等，输出无损画质。

```bash
# 显示图片（自动选择最佳渲染方式）
./lingbox imgcat photo.jpg

# 指定输出宽度（字符列数）
./lingbox imgcat photo.png -w 60

# 手动指定渲染器
./lingbox imgcat photo.jpg -r halfblock   # ANSI ▀ 字符（通用兼容）
./lingbox imgcat photo.jpg -r iterm2      # OSC 1337 无损（默认）
./lingbox imgcat photo.jpg -r kitty       # Kitty 原生协议
./lingbox imgcat photo.jpg -r ascii       # 灰度字符画

# 从标准输入读取
cat photo.png | ./lingbox imgcat

# 交互式浏览多张图片（方向键/空格翻页，q 退出）
./lingbox imgcat photo1.jpg photo2.jpg photo3.png

# 自动展开通配符（适用于引号包裹的参数）
./lingbox imgcat "875*.png"
./lingbox imgcat photo1.jpg "screenshot-*.png"

```

### SSL 工具 (ssl)

#### 证书查看 (ssl cert)

解析并展示 X.509 证书的详细信息：主题与签发者、签名算法、公钥及密钥
强度、有效期（含是否过期）、扩展信息（SAN、密钥用途、SKI/AKI、OCSP、
CRL、证书策略等）。

```bash
# 从文件读取（支持 PEM 或 DER 格式的 .crt 文件）
./lingbox ssl cert server.crt
./lingbox ssl cert -f fullchain.pem

# 直接输入 PEM 内容（单行、带 \n 转义也可）
./lingbox ssl cert '-----BEGIN CERTIFICATE-----...'

# 从标准输入读取
cat cert.pem | ./lingbox ssl cert
```

#### 主机扫描 (ssl host)

连接目标主机，报告其支持的 TLS 协议版本、各版本接受的加密套件（INSECURE
红色 / WEAK 黄色标注）、以及所出示证书的有效期、信任状态和主机名匹配情况。

```bash
# 默认使用 443 端口
./lingbox ssl host www.baidu.com

# 指定端口
./lingbox ssl host https://www.baidu.com:8443
./lingbox ssl host example.com:8443

# 自定义握手超时（默认 5 秒）
./lingbox ssl host www.baidu.com -t 10

# 静默模式：不显示进度（用于批处理/脚本）
./lingbox ssl host www.baidu.com -q
```

扫描进度默认在终端上显示，输出到 stderr（重定向 stdout 不会污染报告）；
stderr 不是终端时自动关闭进度。

说明：Go 的 TLS 客户端不支持 SSL 3.0，无法探测该协议；TLS 1.3 的加密
套件不可逐套件协商，按组列出。

### 车牌归属地查询 (plate)

按省份或直辖市查询车牌代码。参数支持简称（湘）、全称（湖南省）或不带
行政后缀的名称（湖南）。

```bash
# 查询单个省份
./lingbox plate 湘
./lingbox plate 湖南省
./lingbox plate 湖南

# 分页列出全国 31 个省级行政区（Enter 下一页，q 退出）
./lingbox plate

# 调整每页省份数量（交互模式）
./lingbox plate -n 10

# 非交互：管道或重定向输出时一次性全部打印
./lingbox plate | grep 湘
```

### IPv4 子网计算 (ipcalc)

移植自 [Krischan Jodies 的 ipcalc](http://jodies.de/ipcalc)（v0.41）。输入
IP 地址与掩码，计算网络地址、广播地址、Cisco 通配掩码与主机范围，并以易
读的二进制形式展示。指定第二个掩码可以划分子网或超网。

```bash
# 基本计算（省略掩码时默认 /24）
./lingbox ipcalc 192.168.0.1/24

# 支持点分十进制与通配（反）掩码
./lingbox ipcalc 192.168.0.1/255.255.128.0
./lingbox ipcalc 192.168.0.1 0.0.63.255

# 子网划分（第二个掩码大于第一个）
./lingbox ipcalc 192.168.0.1 255.255.255.0 255.255.255.128

# 超网合并（第二个掩码小于第一个）
./lingbox ipcalc 10.0.0.1 255.255.255.0 255.255.0.0

# 地址段去聚合为 CIDR 块
./lingbox ipcalc 192.168.1.10 - 192.168.2.5
./lingbox ipcalc 192.168.1.10 192.168.2.5 -r

# 按主机数拆分网络为子网
./lingbox ipcalc 10.0.0.0/24 -s 100 50 25

# 只打印地址所属类别的自然掩码
./lingbox ipcalc -c 192.168.0.1   # -> 24

# 关闭二进制显示 / 关闭颜色
./lingbox ipcalc 192.168.0.1/24 -b
./lingbox ipcalc 192.168.0.1/24 -n
```

颜色在终端下自动开启（遵循 `NO_COLOR`），可用 `-n` 关闭。原脚本残留的
两行调试输出（"WILDCARD" 与 "INVALID NETMASK"）有意未移植。

### 临时 Web 服务器 (webserver)

以与 `python3 -m http.server` 相同的界面在当前目录启动临时 HTTP 服务器：
启动信息、请求日志格式、目录列表与错误页面均一致。

```bash
# 在 8000 端口服务当前目录（默认）
./lingbox webserver

# 指定目录和端口
./lingbox webserver 8080
./lingbox webserver -d ~/public

# 只绑定本机回环地址
./lingbox webserver -b 127.0.0.1

# 端口 0 自动选取空闲端口（启动信息中显示）
./lingbox webserver 0
```

自动识别 MIME 类型、支持 index.html、URL 解码与目录列表。路径穿越
（".."）会被拦截。请求日志按 python 格式输出到 stderr；Ctrl-C 优雅退出
（输出 "Keyboard interrupt received, exiting."）。

### DBF 文件读取 (dbf)

读取 dBase / FoxPro 数据库表文件（.dbf），支持常见字段类型
（C/N/F/D/L/M/I/T/Y/B）与备注文件（.fpt/.dbt）。

```bash
# 查看文件头、编码与字段信息
./lingbox dbf info 客户.dbf

# 以对齐表格浏览记录（中文按双列宽对齐）
./lingbox dbf view 客户.dbf -n 10

# 默认隐藏已删除记录；--include-deleted 显示（以 * 标记）
./lingbox dbf view 客户.dbf --include-deleted

# 强制指定编码（默认按语言驱动 ID 自动识别，缺失时回退 GBK）
./lingbox dbf view 客户.dbf -e gbk

# 导出为 CSV 或带类型的 JSON
./lingbox dbf export 客户.dbf -o 客户.csv
./lingbox dbf export 客户.dbf --json
```

文本编码按文件语言驱动 ID 自动识别（0x4D/0x7A = GBK），未设置时默认
GBK。带加密标记的表拒绝读取。Microsoft Access（.mdb/.accdb）是另一种
格式，不支持。

### IP 归属地查询 (ipgeo)

使用纯真 IP 库 IPIP.net 格式标准版（qqwry.ipdb）查询 IPv4 和 IPv6 地址的
归属地与运营商，数据来源于
[metowolf/qqwry.ipdb](https://github.com/metowolf/qqwry.ipdb)（每周更新）。

约 41 MB 的数据库文件在首次使用时自动下载到用户缓存目录（优先国内镜像，
失败后依次回退至官方 CDN），之后离线即可使用：

| 平台 | 数据库默认路径 |
|------|----------------|
| macOS | `~/Library/Caches/ling-box/qqwry.ipdb` |
| Linux | `~/.cache/ling-box/qqwry.ipdb`（或 `$XDG_CACHE_HOME/ling-box`） |
| Windows | `%LocalAppData%\ling-box\qqwry.ipdb` |

支持任意标准 IPIP.net `.ipdb` 数据库文件，可通过 `--db` 手动指定。

```bash
# 单个查询（首次使用自动下载数据库）
./lingbox ipgeo 8.8.8.8

# 一次查询多个地址（支持 IPv4 与 IPv6）
./lingbox ipgeo 114.114.114.114 2400:3200::1

# 结构化 JSON 输出（含国家、省、市、区县、运营商、国家代码等）
./lingbox ipgeo --json 8.8.8.8

# 强制更新数据库
./lingbox ipgeo --update 8.8.8.8

# 指定自定义 .ipdb 数据库文件
./lingbox ipgeo --db /path/to/qqwry.ipdb 8.8.8.8
```

## Shell 集成

`lingbox shell install` 会为 `lingbox` 添加 `lb` 别名，并在你登录 shell 的
启动文件中加载 Tab 补全（`~/.bashrc`、`~/.zshrc` 或
`~/.config/fish/config.fish`）。脚本安装会自动执行；使用 Homebrew 或源码
安装时手动执行一次即可：

```bash
lingbox shell install
```

配置片段写在标记注释之间，因此升级后再次执行只会原地更新，不会重复追加。
可用 `--dry-run` 预览结果、`--shell bash|zsh|fish` 覆盖 shell 检测、
`--rc <file>` 指定目标文件，或用 `lingbox shell uninstall` 移除。

如果更愿意自己管理 shell 配置，也可以直接使用 Cobra 生成的补全脚本：

```bash
# Bash
source <(lingbox completion bash)

# Zsh（需先执行 compinit）
source <(lingbox completion zsh)

# Fish
lingbox completion fish | source

# PowerShell
lingbox completion powershell | Out-String | Invoke-Expression
```

启用后，输入 `lb con<Tab>` 即可自动补全为 `convert`。

## 跨平台支持

本工具用纯 Go 编写（无 cgo），可编译为单个无外部库依赖的静态二进制文件，
开箱即可在以下平台构建：

- Windows (x86-64)
- macOS (x86-64, ARM64)
- Linux (x86-64, ARM64)

## 发布流程

打标签并推送即可触发自动发布：

```bash
git tag v1.0.0
git push origin v1.0.0
```

GitHub Actions 会自动：
1. 构建各平台二进制（Linux x86-64/ARM64、Windows x86-64、macOS x86-64/ARM64）
2. 根据提交记录生成发布说明
3. 创建 GitHub Release 并上传所有二进制文件

## 命令速查

| 命令 | 用途 | 示例 |
|------|------|------|
| `url` | URL 编解码 | `url -e '你好'` |
| `base64` | Base64 编解码 | `base64 -e 'Hello'` |
| `bcrypt` | 密码哈希 | `bcrypt -g mypass` |
| `qrcode` | 二维码生成 | `qrcode 'text' -o qr.png` |
| `password` | 随机密码 | `password -l 24 -c 5` |
| `uuid` | UUID 生成 | `uuid -n 5 -t v7` |
| `convert` | 格式转换（JSON/YAML/CSV/Markdown） | `convert -i data.json -o data.yaml` |
| `json format` | JSON 格式化 | `json format data.json` |
| `json verify` | JSON 语法校验 | `json verify data.json` |
| `unicode` | Unicode 编解码 | `unicode -e '你好'` |
| `color` | 颜色转换 | `color '#FF0000'` |
| `bmi` | BMI 计算 | `bmi 170 65` |
| `base` | 进制转换 | `base FF -f hex` |
| `date` | 日期计算 | `date diff 2026-01-01 2026-07-26` |
| `imgcat` | 终端图片显示 | `imgcat photo.jpg` |
| `ssl` | SSL 证书查看 | `ssl cert server.crt` |
| `ssl host` | TLS 主机扫描 | `ssl host www.baidu.com` |
| `plate` | 车牌归属地查询 | `plate 湘` |
| `ipcalc` | IPv4 子网计算 | `ipcalc 192.168.0.1/24` |
| `webserver` | 临时 HTTP 服务器 | `webserver -d . 8080` |
| `dbf` | dBase/FoxPro 表文件读取 | `dbf view 客户.dbf` |
| `ipgeo` | IPv4/IPv6 归属地查询（qqwry.ipdb） | `ipgeo 8.8.8.8` |

完整帮助：`lingbox <command> --help`

## 开源协议

Apache License 2.0
