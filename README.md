# 收藏品管理

一个本地单机、离线可用的收藏品与尾款管理系统。Windows 便携版只有一个 exe，
双击即用；数据保存在 exe 同级的 `data/` 目录，可以整体拷到 U 盘。

## 下载

- GitHub 仓库：https://github.com/Charlie5101/collectibles-manager
- Windows 版下载：https://github.com/Charlie5101/collectibles-manager/releases

## 功能

- 收藏品库：名称、IP/系列、厂商、分类、比例、数量、渠道、订单号、下单日期、官方价、标签、备注
- 新增藏品草稿：填写内容在切换页面后保留，成功创建后清除；底部「清空」可二次确认恢复空白表单
- 购买类型：预售 / 现货；现货不套用出货延期，尾款直接按原应付日期算逾期
- 新增预售时定金实付日期默认使用下单日期
- 预售已到货时，尾款应付日期默认使用实际出货日期；未到货时使用预计出货日期
- 新增预售时尾款可选择未支付/已支付；已支付日期已到货默认实际出货日期，否则默认下单日期
- 现货首笔款项默认全款，可记录已付或未付；日期默认跟随下单日期，可手动修改
- 收藏品库多维筛选：状态、分类、厂商、IP、比例/尺寸、购买渠道、标签、官方价（折合人民币）区间、日期范围，可组合并一键清空；切换条件时原地刷新并保持滚动位置
- 多种排序：名称、官方价、下单/到货/预计出货/实际出货日期、状态、分类、厂商、IP、比例，支持手动拖拽自定义排序（实时让位、死区防抖、保存后保持滚动位置）
- 批量修改：按字段替换 IP/系列、厂商、分类、购买渠道、标签，支持清空和标签去重
- 更新汇率时静默刷新当前页面，保持滚动位置，不整页跳转
- 金额隐藏：侧边栏「待付」旁小眼睛图标一键隐藏全部只读金额（`¥ ****` / `CNY ****`），状态本地保存，编辑表单不受影响
- 新增藏品首笔款项支持填写邮费，自动创建运费款项，日期默认跟随尾款/全款规则
- 多图片上传：支持本机截图、Ctrl+V 粘贴、拖拽文件；截图后自动保存到当前藏品
- 多图主图：点击缩略图即切换大图并设为主图，卡片封面同步；删除主图自动顺延
- 截图方式可在设置中切换：默认内置截图（自绘冻结画面，多显示器独立选择），也可切换为系统截图（Windows 截图工具）
- 内置截图取消后可立即重试，不会因为上一次取消而连续失败
- 款项管理：一个收藏品可挂多笔定金 / 尾款 / 运费 / 其他，支持任意币种
- 无定金场景：定金留空、只填尾款即可，状态自动区分「待付全款 / 已付全款待发货」
- 只付定金、未录尾款：状态为「待补尾款」，不会误显示已结清；补录后自动变「待付尾款」
- 新增「实际出货日期」：尾款逾期按「实际出货 + 7 天」与「原应付日期」中较晚者计算
- 未填实际出货日期时尾款不判逾期，归入「货品延期」；已出货仍在 7 天宽限期内也显示为延期
- 新增藏品时，填了预计发售/出货且尾款应付留空，会自动用预计出货日期作为尾款应付日期
- 每笔款项保存录入时的汇率快照；已付款项不受汇率波动影响
- 任意币种 + 手动汇率 + 一键联网更新（open.er-api.com）
- 尾款看板：
  - 待付总额、尾款待付、本月应付、逾期未付
  - 未来 30 / 60 / 90 天现金流
  - 按应付月份分组
  - 按厂商 / IP / 分类 / 款项类型分布
  - 已付定金 vs 待付尾款 vs 运费的成本构成
  - 逾期提醒、货品延期与即将到期列表
- 自动备份（启动时保留最近 10 份）、手动备份、CSV 导出
- 详细日志开关默认关闭，只保留错误和自动备份；开启后每次截图只记录一行耗时
- 可选的局域网访问：手机同一 Wi-Fi 下查看尾款看板，6 位访问码保护

## 技术栈

| 层 | 选型 |
|---|---|
| 语言 | Go 1.26 |
| 桌面壳 | Wails v2（WebView2，无需 cgo） |
| 数据 | SQLite（modernc.org/sqlite，纯 Go） |
| 界面 | 原生 HTML / CSS / JS，内嵌 `web/`，无 Node 构建 |
| 截图 | Windows 截图工具 + `golang.design/x/clipboard` + 自动关闭新窗口 |
| 打包 | 交叉编译 Windows x64 + windres 资源（图标/版本/清单） |

前端资源、SQLite 驱动、WebView2 加载器全部编译进 exe，Windows 端无需安装任何依赖。
Win10 1803+ / Win11 自带 WebView2 运行时；缺失时程序会弹出安装链接。

## 目录

```
main.go                 启动、数据目录、日志、备份
gui_windows.go          Wails 原生窗口（Windows）
gui_other.go            浏览器开发模式（Linux/macOS）
internal/model          数据结构与字典
internal/store          SQLite：建表、迁移、CRUD、备份
internal/service        金额折算、汇率、尾款统计
internal/api            REST API、静态资源、局域网与访问码
web                     前端页面（go:embed）
build                   icon.ico / app.rc / app.manifest / 使用说明
scripts                 gen_icon.py / build-windows.sh / dev.sh / package.py
```

## 开发

```bash
# 安装 Go 1.26 后
VERSION=1.0.0 ./scripts/build-windows.sh   # 需要 mingw-w64（windres）
./scripts/dev.sh                            # 浏览器模式，数据在 .devdata
go test ./...
```

Windows 交叉编译只依赖：

- Go 1.26
- `x86_64-w64-mingw32-windres`（mingw-w64）

不需要 cgo，不需要 Node，不需要 Wine。

## 数据模型

```
items 1 ─── n payments
      1 ─── n images
currencies（code, rate_to_cny, ...）
settings（rate_mode, lan_enabled, lan_port, lan_token, ...）
```

金额规则：

- 每笔款项：`amount` + `currency` + `rate_snapshot`
- 已付款项统计使用 `rate_snapshot`
- 未付款项按设置选择「当前汇率」或「录入快照」
- 所有汇总统一折算为 CNY

## API 摘要

```
GET    /api/health
GET    /api/items
       参数：q, status, brand, ip, category, scale, channel, tag,
             purchaseType, priceMin, priceMax, dateField, dateFrom, dateTo, sort
POST   /api/items
PUT    /api/items/order
POST   /api/items/bulk-rename
GET    /api/items/{id}
PUT    /api/items/{id}
DELETE /api/items/{id}
POST   /api/items/{id}/payments
POST   /api/items/{id}/images
POST   /api/items/{id}/screenshot
PUT    /api/payments/{id}
DELETE /api/payments/{id}
DELETE /api/images/{id}
PUT    /api/images/{id}/primary
GET    /media/{filename}
GET    /api/stats
GET    /api/meta
GET    /api/facets
GET    /api/currencies
POST   /api/currencies
DELETE /api/currencies/{code}
POST   /api/rates/refresh
GET    /api/settings
PUT    /api/settings
POST   /api/backup
GET    /api/backups
GET    /api/export.csv
POST   /api/export
```

排序参数 `sort` 支持：

```
updated, created, name, name_desc, price, price_asc,
preorder_desc, preorder_asc, arrival_desc, release_asc,
actual_ship_desc, status, category, brand, ip, scale, manual
```

## 版本管理

- Git 仓库：https://github.com/Charlie5101/collectibles-manager
- 默认分支：`main`
- 版本标签：`v1.2.21`
- GitHub Releases：https://github.com/Charlie5101/collectibles-manager/releases

`dist/`、`data/`、`.devdata/`、生成的 syso 和图标、日志、exe/zip 都不进入 Git 仓库。
发布新版本时：

```bash
go test ./...
VERSION=x.y.z ./scripts/build-windows.sh
git add .
git commit -m "feat: ..."
git tag -a vx.y.z -m "收藏品管理 x.y.z"
git push
git push origin vx.y.z
gh release create vx.y.z dist/... --title "vx.y.z"
```

## 数据安全

- SQLite WAL，单连接，退出时 checkpoint
- 启动自动备份到 `data/backups/`，保留最近 10 份
- 图片存 `data/images/`，导出 CSV 带 UTF-8 BOM，Excel 直接打开
- 局域网默认关闭；开启后需要访问码，只读写本机数据库

## 许可证

本项目使用 **GNU General Public License v3.0**，完整文本见 [LICENSE](LICENSE)。

源码地址：https://github.com/Charlie5101/collectibles-manager

