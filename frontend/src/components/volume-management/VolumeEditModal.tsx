import type { FormInstance } from 'antd'
import React from 'react'
import { Form, Input, Modal } from 'antd'

interface VolumeEditModalProps {
  volumeEditModalVisible: boolean
  setVolumeEditModalVisible: React.Dispatch<React.SetStateAction<boolean>>
  handleSaveVolume: () => Promise<void>
  isSavingVolume: boolean
  volumeEditForm: FormInstance<any>
}

export default function VolumeEditModal({
  volumeEditModalVisible,
  setVolumeEditModalVisible,
  handleSaveVolume,
  isSavingVolume,
  volumeEditForm
}: VolumeEditModalProps) {
  return (
    <Modal
        title="编辑卷信息"
        open={volumeEditModalVisible}
        onCancel={() => setVolumeEditModalVisible(false)}
        onOk={handleSaveVolume}
        confirmLoading={isSavingVolume}
        okText="保存"
        cancelText="取消"
        width={720}
        destroyOnClose
      >
        <Form
          form={volumeEditForm}
          layout="vertical"
        >
          <Form.Item
            name="title"
            label="卷名称"
            rules={[{ required: true, message: '请输入卷名称' }]}
          >
            <Input placeholder="请输入卷名称" maxLength={120} />
          </Form.Item>

          <Form.Item
            name="theme"
            label="主题"
            rules={[{ required: true, message: '请输入卷主题' }]}
          >
            <Input.TextArea
              rows={3}
              placeholder="请输入本卷主题"
              maxLength={300}
              showCount
            />
          </Form.Item>

          <Form.Item
            name="contentOutline"
            label="大纲"
            rules={[{ required: true, message: '请输入卷大纲' }]}
          >
            <Input.TextArea
              rows={12}
              placeholder="请输入本卷大纲"
              showCount
              maxLength={20000}
            />
          </Form.Item>
        </Form>
      </Modal>
  )
}
