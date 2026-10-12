import request from './request'

export interface GeneratorAdmin {
  id: number
  name: string
  description: string
  icon: string
  prompt: string
  category: string
  sortOrder: number
  status: number
  createdAt?: string
  updatedAt?: string
}

export const adminGeneratorService = {
  list: () => request.get<{ records?: GeneratorAdmin[]; data?: GeneratorAdmin[] }>('/generators'),
  create: (data: Partial<GeneratorAdmin>) => request.post('/generators', data),
  update: (id: number, data: Partial<GeneratorAdmin>) => request.put(`/generators/${id}`, data),
  remove: (id: number) => request.delete(`/generators/${id}`),
}
