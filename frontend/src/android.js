// Available only in the trusted local page of the Android WebView.
export const androidApp = window.KeytopAndroid || null

export async function saveDownload(blob, filename) {
  if (androidApp?.saveBackup && filename.endsWith('.plbackup')) {
    const encoded = await new Promise((resolve, reject) => {
      const reader = new FileReader()
      reader.onload = () => resolve(String(reader.result).split(',')[1])
      reader.onerror = () => reject(Error('读取备份文件失败'))
      reader.readAsDataURL(blob)
    })
    androidApp.saveBackup(encoded, filename)
    return
  }
  const url = URL.createObjectURL(blob), anchor = document.createElement('a')
  anchor.href = url; anchor.download = filename; anchor.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}
