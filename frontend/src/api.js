export const CODES = {
  NOT_CONFIGURED: '尚未初始化账号密码，请先完成配置',
  INVALID_ROOM: '请填写房间号',
  INVALID_STAFF: '请选择登记人',
  PLATE_LOCKED: '正常成功记录的车牌不可修改，仅车牌异常时允许修正',
  INVALID_PLATE: '车牌号格式不正确，请检查省份简称与位数',
  INVALID_CODE: '请输入无牌车编码',
  IN_PROGRESS: '该车辆正在抵扣中，请勿重复提交',
  DUPLICATE: '该车辆本次停车已登记成功',
  PREVIEW_CHANGED: '抵扣预览已更新，请重新确认',
  VERIFICATION_REQUIRED: '该车辆存在结果待核实的抵扣，请先核实',
  REASON_REQUIRED: '请填写修正或核实的依据',
  COUPON_LIMIT: '当前券库存或单次使用上限无法覆盖所需抵扣',
  CAR_NOT_FOUND: '车辆未入场，未找到在场记录，请确认车牌或让车辆先入场',
  COUPON_EMPTY: '抵扣券库存不足，请联系管理员补充',
  CONFIRM_FAILED: '抵扣提交失败',
  LOGIN_FAILED: '科拓账号登录失败，请检查账号密码',
  NETWORK: '网络或接口异常，请稍后重试',
  SERVER_ERROR: '本地服务异常',
  SERVICE_PAUSED: '登记服务已暂停，请从系统托盘恢复后再提交'
}

export function api(path, opts) {
  return fetch(path, opts).then(async (r) => {
    const data = await r.json()
    if (!r.ok) throw new Error(data.detail || data.code || 'HTTP_' + r.status)
    return data
  }).catch((e) => {
    // fetch rejects with TypeError when the network is down or the local
    // service is unreachable; surface a uniform prompt and notify the banner.
    if (e instanceof TypeError) {
      window.dispatchEvent(new CustomEvent('app-network-error'))
      const err = new Error(CODES.NETWORK)
      err.code = 'NETWORK'
      err.network = true
      throw err
    }
    throw e
  })
}

export function postJson(path, body, opts = {}) {
  return api(path, {
    ...opts,
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body)
  })
}

export function normPlate(v) {
  return String(v || '').toUpperCase().replace(/[\s._\-·•]/g, '')
}
