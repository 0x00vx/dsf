# dsf

`dsf` adalah alat baris perintah lokal untuk mengecilkan ukuran berkas gambar,
PDF, dan DOCX. Saat ini, dsf memproses JPEG, PNG, DOCX, dan PDF secara lokal.

## Persyaratan

- Go 1.26 atau lebih baru
- PowerShell untuk contoh penggunaan di Windows

## Build

Dari folder proyek, jalankan:

```powershell
go build -o dsf.exe .\cmd\dsf
```

Perintah ini membuat `dsf.exe` di folder proyek. Untuk menjalankan `dsf` dari
folder mana pun, pasang ke folder bin Go:

```powershell
go install .\cmd\dsf
```

`go install` memasang `dsf.exe` ke `GOBIN`, atau ke folder `bin` di dalam
`GOPATH` jika `GOBIN` belum diatur. Pastikan folder tersebut ada di PATH
pengguna melalui Windows Environment Variables, lalu buka PowerShell baru.
Untuk melihat lokasi folder bin Go:

```powershell
$goBin = go env GOBIN
if (-not $goBin) { $goBin = Join-Path (go env GOPATH) 'bin' }
$goBin
```

Untuk menambahkan folder itu hanya pada sesi PowerShell saat ini:

```powershell
$env:Path += ";$goBin"
```

Pastikan PowerShell dapat menemukan program:

```powershell
Get-Command dsf
```

## Penggunaan

Jalankan `dsf` di folder yang berisi berkas:

```powershell
Set-Location C:\path\to\folder
dsf
```

Menu hanya menampilkan berkas di folder tersebut, bukan subfoldernya. Format
yang dapat diproses saat ini adalah JPG, JPEG, PNG, DOCX, dan PDF. Format lain
ditampilkan sebagai tidak didukung dan tidak dapat dipilih. Tombol menu:

- Panah atas/bawah: pindah pilihan
- Space: pilih atau batalkan pilihan
- `a`: pilih semua format yang didukung; tekan lagi untuk mengosongkan pilihan
- Enter: lanjutkan
- Esc: batal

Pilih tingkat kompresi dengan panah atas/bawah lalu Enter. Tingkat Medium
menjadi pilihan awal. Setelah itu, pilih batas maksimum sisi terpanjang gambar:
ukuran asli (default), 1920 px, atau 1280 px. Gambar yang sudah lebih kecil
tidak diperbesar; rasio aspek selalu dipertahankan. Batas ini berlaku pada
berkas JPG/PNG yang dipilih langsung, bukan gambar di dalam DOCX. Gunakan
panah atas/bawah lalu Enter untuk memilih; Esc membatalkan.

JPEG memakai kualitas 85 (Light), 75 (Medium), atau 60 (Strong). Informasi
orientasi EXIF dipertahankan agar gambar tetap tampil dengan orientasi yang
benar. PNG dikodekan dengan kompresi lossless dan tetap mempertahankan
transparansi; warna tidak dikuantisasi atau dikurangi.
DOCX dikemas ulang setelah gambar JPEG/PNG di dalamnya diproses dengan aturan
kompresi yang sama, tetapi tanpa downscaling.

Untuk PDF, dsf memakai Ghostscript jika `gswin64c.exe` atau `gswin32c.exe`
tersedia di PATH: Light menggunakan preset `/printer`, Medium `/ebook`, dan
Strong `/screen`. Ghostscript tidak dibundel atau dipasang otomatis. Tanpanya,
dsf menampilkan peringatan sebelum memproses PDF, lalu memakai pdfcpu untuk
optimasi struktur tanpa merekompres atau menurunkan resolusi gambar. Ringkasan
menampilkan engine yang dipakai untuk berkas yang diproses. PDF pindaian mungkin
tidak menjadi lebih kecil dan akan dilaporkan sebagai `already optimized`.
Penulisan ulang dengan Ghostscript dapat menghilangkan elemen nonvisual seperti
komentar atau bookmark. Berkas asli tetap tidak disentuh dan hasil hanya
disimpan jika lebih kecil.

### Memasang Ghostscript di Windows

1. Unduh dan pasang Ghostscript 64-bit dari
   [situs resmi Ghostscript](https://ghostscript.com/releases/gsdnld.html).
   Berkas command-line yang dipakai dsf bernama `gswin64c.exe` (versi 32-bit
   memakai `gswin32c.exe`).
2. Temukan folder yang berisi berkas tersebut. Umumnya berbentuk
   `C:\Program Files\gs\gs<version>\bin`; ganti `<version>` dengan nama folder
   versi yang terpasang.
3. Tambahkan folder `bin` itu ke PATH pengguna melalui **Edit environment
   variables for your account** → **Path** → **Edit** → **New**. Tutup dan buka
   kembali PowerShell agar PATH terbaru berlaku.

Untuk mengaktifkannya hanya pada sesi PowerShell saat ini, ganti contoh path
berikut dengan folder instalasi yang ditemukan:

```powershell
$gsBin = 'C:\Program Files\gs\gs<version>\bin'
$env:Path += ";$gsBin"
```

Pastikan PowerShell menemukan Ghostscript sebelum menjalankan `dsf`:

```powershell
Get-Command gswin64c.exe, gswin32c.exe -ErrorAction SilentlyContinue
```

Jika Ghostscript tidak ditemukan, dsf akan memperingatkan bahwa PDF memakai
pdfcpu. Periksa ringkasan untuk melihat engine yang benar-benar digunakan.

Ghostscript tersedia di bawah lisensi AGPLv3 atau lisensi komersial dari
Artifex. Periksa [ketentuan lisensi Ghostscript](https://ghostscript.com/licensing/)
sebelum menggunakan atau mendistribusikan instalasi Ghostscript.

dsf memproses beberapa berkas secara paralel, menampilkan kemajuan, lalu
merangkum ukuran sebelum/sesudah, persentase penghematan, dan alasan setiap
kegagalan. Berkas rusak yang gagal diproses tidak menghentikan berkas lainnya.

Saat ini dsf mendukung JPEG, PNG, DOCX, dan PDF. Format lain ditampilkan
sebagai tidak didukung; tidak ada fase dukungan format tambahan yang sedang
direncanakan.

## Berkas hasil

Berkas hasil disimpan di samping berkas asli dengan format yang sama. Nama
berkas memakai akhiran `_dsf`, tanpa menimpa atau mengubah berkas asli:

- `photo.jpg` menjadi `photo_dsf.jpg`
- `annual report.pdf` menjadi `annual report_dsf.pdf`
- Jika nama itu sudah ada, gunakan `photo_dsf_2.jpg`, lalu `photo_dsf_3.jpg`,
  dan seterusnya.
- Jika hasil tidak lebih kecil, hasil sementara dibuang dan dsf melaporkan
  `already optimized`.
