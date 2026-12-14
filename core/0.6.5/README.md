# Ядро ChaMi VPN для Android 0.6.5

Для APK **0.6.5** использованы [Go-обвязка из 0.2.6](../0.2.6/android/native/), Go 1.27.4 и [Xray-core на коммите `ef39934e3a31`](https://github.com/chami-vpn/chami-core/tree/ef39934e3a318d451e0231639c5af915e144bfc4). [Лицензии и уведомления](../../THIRD_PARTY_NOTICES.md)

## Соберите библиотеку

Выполните [подготовку окружения и клонирование](../0.2.6/README.md#соберите-библиотеку). В свежей копии репозитория перейдите в `core/0.2.6`. Перед сборкой укажите версию ядра из APK 0.6.5 и загрузите её контрольные суммы.

```sh
cd android/native
go mod edit -replace=github.com/xtls/xray-core=github.com/chami-vpn/chami-core@v0.0.0-20261213221713-ef39934e3a31
go mod download github.com/xtls/xray-core
cd ../..
```

В [скрипте сборки](../0.2.6/tools/build-android-core.py) задайте для `GEO_RELEASE` значение `202612102204`. В `GEO_HASHES` укажите SHA‑256 файлов из [выпуска баз маршрутизации](https://github.com/Loyalsoldier/v2ray-rules-dat/releases/tag/202612102204).

| Ключ | SHA‑256 |
| --- | --- |
| `geoip` | `ac3e7bb90566c300e97c7f24028636391726958ee0d566410d7db27310517f68` |
| `geosite` | `47af8437698219b249a615e2397a812b7845200a163a24ed866abd6fc264b155` |

Из папки `core/0.2.6` запустите `python3 tools/build-android-core.py build`. При перепаковке скрипт заменит библиотеки и сохранит базы маршрутизации из исходного APK.

## Перепакуйте APK и подпишите своим ключом

Скачайте [ChaMi-Android.apk для 0.6.5](https://github.com/chami-vpn/chami-android/releases/download/v0.6.5/ChaMi-Android.apk) и поместите его в `core/0.2.6`. SHA‑256 файла:

```text
525fc6cdb3d42ca3d99df0c7b209e9a83c8ec09083f8fc09b71653c75375d2b0
```

Запустите из этой папки:

```sh
python3 tools/repack-apk.py ChaMi-Android.apk build/libv2ray.aar build/unsigned.apk
```

Затем выполните [выравнивание и подпись APK](../0.2.6/README.md#перепакуйте-apk-и-подпишите-своим-ключом) по командам, начиная с настройки `bt`. Используйте тестовое устройство или эмулятор без официальной версии ChaMi VPN.
