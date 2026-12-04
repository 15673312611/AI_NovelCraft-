export const registrationEmailMessage = '仅支持 QQ、163、126、139、189、沃邮箱等常用国内邮箱，不支持海外邮箱'
const registrationEmailPattern = /^[a-zA-Z0-9][a-zA-Z0-9._%+-]*@[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(?:\.[a-zA-Z0-9](?:[a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)+$/
const allowedRegistrationEmailDomains = new Set([
  'qq.com',
  'foxmail.com',
  'vip.qq.com',
  '163.com',
  '126.com',
  'yeah.net',
  'vip.163.com',
  'sina.com',
  'sina.cn',
  'sohu.com',
  '139.com',
  '189.cn',
  'wo.cn',
  '21cn.com',
  'aliyun.com',
  'tom.com',
  'eyou.com',
  '263.net',
  'china.com',
])

export const isAllowedRegistrationEmail = (value: string) => {
  const email = value.trim().toLowerCase()
  if (!registrationEmailPattern.test(email)) return false
  const at = email.lastIndexOf('@')
  return at > 0 && allowedRegistrationEmailDomains.has(email.slice(at + 1))
}

