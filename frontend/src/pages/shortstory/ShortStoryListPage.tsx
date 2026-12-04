import React, { useEffect, useMemo, useState } from 'react';
import { Button, Input, Progress, Spin } from 'antd';
import { PlusOutlined, SearchOutlined } from '@ant-design/icons';
import { ArrowRightIcon, BoltIcon } from '@heroicons/react/24/outline';
import { useNavigate } from 'react-router-dom';
import { shortStoryService, ShortNovel } from '../../services/shortStoryService';
import dayjs from 'dayjs';
import '../FactoryListPage.css';

const STATUS_FILTERS = [
  { key: 'all', label: '全部项目' },
  { key: 'running', label: '生成中' },
  { key: 'completed', label: '已完成' },
  { key: 'draft', label: '草稿 / 暂停' },
];

const ShortStoryListPage: React.FC = () => {
  const navigate = useNavigate();
  const [novels, setNovels] = useState<ShortNovel[]>([]);
  const [loading, setLoading] = useState(true);
  const [activeFilter, setActiveFilter] = useState<string>('all');
  const [keyword, setKeyword] = useState<string>('');

  useEffect(() => {
    loadData();
  }, []);

  const loadData = async () => {
    try {
      const response = await shortStoryService.list();
      setNovels(Array.isArray(response) ? response : (response as any).data || []);
    } catch (error) {
      console.error('加载列表失败', error);
    } finally {
      setLoading(false);
    }
  };

  const renderStatusPill = (status: string) => {
    switch (status) {
      case 'WORKFLOW_RUNNING':
        return (
          <span className="factory-status-pill running">
            <span className="factory-status-dot" /> 生成中
          </span>
        );
      case 'WORKFLOW_PAUSED':
        return (
          <span className="factory-status-pill paused">
            <span className="factory-status-dot" /> 已暂停
          </span>
        );
      case 'COMPLETED':
        return (
          <span className="factory-status-pill completed">
            <span className="factory-status-dot" /> 已完成
          </span>
        );
      case 'FAILED':
        return (
          <span className="factory-status-pill failed">
            <span className="factory-status-dot" /> 失败
          </span>
        );
      default:
        return (
          <span className="factory-status-pill draft">
            <span className="factory-status-dot" /> 草稿
          </span>
        );
    }
  };

  const filteredNovels = useMemo(() => {
    const kw = keyword.trim().toLowerCase();
    return novels.filter((item) => {
      if (activeFilter === 'running' && item.status !== 'WORKFLOW_RUNNING') return false;
      if (activeFilter === 'completed' && item.status !== 'COMPLETED') return false;
      if (activeFilter === 'draft' && item.status !== 'DRAFT' && item.status !== 'WORKFLOW_PAUSED') {
        return false;
      }
      if (!kw) return true;
      return (
        item.title?.toLowerCase().includes(kw) ||
        item.idea?.toLowerCase().includes(kw)
      );
    });
  }, [activeFilter, keyword, novels]);

  return (
    <div className="factory-list-page">
      <div className="factory-header">
        <div className="factory-header-top">
          <div>
            <h1 className="factory-title">
              <span className="factory-title-icon-wrap">
                <BoltIcon className="factory-title-svg" />
              </span>
              <span>短篇小说工厂</span>
              <span className="factory-count-badge">{novels.length}</span>
            </h1>
            <p className="factory-subtitle">从灵感到完整成稿，批量推进每一部短篇创作项目。</p>
          </div>
          <Button
            type="primary"
            icon={<PlusOutlined />}
            className="factory-create-btn"
            onClick={() => navigate('/short-stories/create')}
          >
            新建短篇
          </Button>
        </div>

        <div className="factory-filter-row">
          <div className="factory-filter-pills">
            {STATUS_FILTERS.map((tab) => (
              <button
                key={tab.key}
                type="button"
                className={`factory-filter-pill ${activeFilter === tab.key ? 'active' : ''}`}
                onClick={() => setActiveFilter(tab.key)}
              >
                {tab.label}
              </button>
            ))}
          </div>

          <Input
            allowClear
            prefix={<SearchOutlined style={{ color: '#94a3b8' }} />}
            placeholder="搜索短篇名称或灵感..."
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            className="factory-search-input"
          />
        </div>
      </div>

      {loading ? (
        <div className="factory-state-box">
          <Spin size="large" tip="正在加载短篇项目..." />
        </div>
      ) : filteredNovels.length === 0 ? (
        <div className="factory-state-box">
          <div className="factory-empty-icon">
            <BoltIcon />
          </div>
          <h3>{novels.length === 0 ? '还没有短篇项目' : '没有符合条件的短篇'}</h3>
          <p>
            {novels.length === 0
              ? '输入一句话灵感与目标章数，快速生成高完成度的短篇小说。'
              : '切换筛选状态或清空搜索关键词试试。'}
          </p>
          <Button
            type="primary"
            icon={<PlusOutlined />}
            className="factory-create-btn"
            onClick={() => navigate('/short-stories/create')}
          >
            新建短篇
          </Button>
        </div>
      ) : (
        <div className="shortstory-grid">
          {filteredNovels.map((item) => {
            const total = item.chapterCount || 0;
            const current = item.currentChapter || 0;
            const percent = total > 0 ? Math.min(100, Math.round((current / total) * 100)) : 0;

            return (
              <article
                key={item.id}
                className="shortstory-card"
                onClick={() => navigate(`/short-stories/${item.id}`)}
              >
                <div className="shortstory-card-head">
                  {renderStatusPill(item.status)}
                  <span className="shortstory-chapter-ratio">
                    {current} / {total} 章
                  </span>
                </div>

                <h3 className="shortstory-card-title">{item.title}</h3>
                <p className="shortstory-card-idea">{item.idea || '暂无灵感描述'}</p>

                <div className="shortstory-progress-block">
                  <div className="shortstory-progress-top">
                    <span>
                      {item.totalWords > 0
                        ? `已成稿 ${item.totalWords.toLocaleString()} 字`
                        : item.targetWords > 0
                        ? `目标 ${item.targetWords.toLocaleString()} 字`
                        : '生成进度'}
                    </span>
                    <strong>{percent}%</strong>
                  </div>
                  <Progress
                    percent={percent}
                    showInfo={false}
                    size="small"
                    strokeColor={
                      item.status === 'COMPLETED'
                        ? { from: '#10b981', to: '#14b8a6' }
                        : item.status === 'WORKFLOW_PAUSED'
                        ? '#f59e0b'
                        : { from: '#0ea5e9', to: '#4f46e5' }
                    }
                    trailColor="#e2e8f0"
                    status={item.status === 'WORKFLOW_RUNNING' ? 'active' : 'normal'}
                  />
                </div>

                <div className="shortstory-card-footer">
                  <span className="factory-card-time">
                    更新于 {dayjs(item.updatedAt).format('MM-DD HH:mm')}
                  </span>
                  <span className="factory-enter-link">
                    进入工作台 <ArrowRightIcon className="factory-enter-arrow" />
                  </span>
                </div>
              </article>
            );
          })}
        </div>
      )}
    </div>
  );
};

export default ShortStoryListPage;
