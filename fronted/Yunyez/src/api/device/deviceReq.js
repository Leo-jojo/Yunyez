// 查询设备列表
import request from '@/utils/request'

export function getDeviceList(data) {
  return request.get('/device/fetch', { params: data })
}
