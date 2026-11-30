# Лицензии сторонних компонентов ChaMi VPN для Android

Сведения ниже относятся к Android 0.1.2. Авторские права на сторонние компоненты сохраняются за их правообладателями. Тексты лицензий находятся в папке [licenses](licenses/).

Для предыдущего выпуска 0.1.0 доступны [исходники обвязки и инструкция по пересборке](core/0.1.0/) и [лицензионные уведомления для этого выпуска](https://github.com/chami-vpn/chami-android/blob/7efb9ebe5ad260e6c1ba6bcb275d25cf03d8119e/THIRD_PARTY_NOTICES.md).

Для выпуска 0.1.1 доступны [исходники обвязки и инструкция по пересборке](core/0.1.1/) и [лицензионные уведомления](https://github.com/chami-vpn/chami-android/blob/2bbe205b152bb869896517bd6f13cf70ecee8341/THIRD_PARTY_NOTICES.md).

## Ядро и обвязка Android

- **Xray-core** — Mozilla Public License 2.0 ([текст](licenses/MPL-2.0.txt)). ChaMi VPN включает изменённую версию ядра из публичного форка. [Исходный проект](https://github.com/XTLS/Xray-core) · [Исходный код ядра для 0.1.2, коммит `2aebf9b6f682`](https://github.com/chami-vpn/chami-core/tree/2aebf9b6f682626c964222b2b9db1badaaeb85b3).
- **AndroidLibXrayLite** — GNU Lesser General Public License v3.0. Изменённая обвязка на основе AndroidLibXrayLite входит в APK в составе `libgojni.so`. [Исходники обвязки для Android 0.1.2, скрипты сборки и инструкция по перепаковке APK](core/0.1.2/). [Исходный проект](https://github.com/2dust/AndroidLibXrayLite/tree/2ffe5f794a32ba15b122e177b5acffc6f11c4959) · [LGPL‑3.0](licenses/LGPL-3.0.txt) · [GPL‑3.0](licenses/GPL-3.0.txt).
- **Go**, © The Go Authors — стандартная библиотека и среда выполнения Go 1.27.4. [Лицензионное уведомление Go](licenses/Go-BSD-3-Clause.txt). [Тексты лицензий и уведомлений зависимостей Go](core/0.1.2/Go-dependency-notices.txt).

## Данные маршрутизации

**Loyalsoldier/v2ray-rules-dat** — проект распространяется по [GPL‑3.0](licenses/GPL-3.0.txt). Файлы `geoip.dat` и `geosite.dat` взяты из выпуска [`202611222203`](https://github.com/Loyalsoldier/v2ray-rules-dat/releases/tag/202611222203). Скрипты сборки и сведения об источниках данных доступны в [дереве соответствующего коммита](https://github.com/Loyalsoldier/v2ray-rules-dat/tree/9a1fbf47e0a1f673eac87ebe90178db5ecd7d21c). GeoIP включает данные GeoLite2, созданные [MaxMind](https://www.maxmind.com/). Сведения о генерации GeoIP доступны в [Loyalsoldier/geoip](https://github.com/Loyalsoldier/geoip).

## Библиотеки Android и изображения

- Библиотеки AndroidX, Jetpack Compose, CameraX и другие зависимости перечислены в [списке артефактов релизной сборки](licenses/Android-runtime-dependencies.md). Сопроводительные файлы собраны в [Android-dependency-notices.txt](licenses/Android-dependency-notices.txt). [Текст Apache License 2.0](licenses/Apache-2.0.txt).
- Изображения флагов предоставлены [Flagpedia.net](https://flagpedia.net/download) через [FlagCDN](https://flagcdn.com/).
