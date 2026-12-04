import React, { useEffect, useMemo, useState } from 'react';
import { Button, Input, Progress, Spin } from 'antd';
import { PlusOutlined, SearchOutlined } from '@ant-design/icons';
import { ArrowRightIcon, FilmIcon } from '@heroicons/react/24/outline';
import { useNavigate } from 'react-router-dom';
import { videoScriptService, VideoScript } from '../../services/videoScriptService';
import dayjs from 'dayjs';
import '../FactoryListPage.css';

const STATUS_FILTERS = [
  { key: 'all', label: '全部系列' },
  { key: 'running', label: '生成中' },
  { key: 'completed', label: '已完成' },
  { key: 'draft', label: '草稿 / 暂停' },
];

const VideoScriptListPage: React.FC = () => {
  const navigate = useNavigate();
  const [scripts, setScripts] = useState<VideoScript[]>([]);
  const [loading, setLoading] = useState(true);
  const [activeFilter, setActiveFilter] = useState<string>('all');
  const [keyword, setKeyword] = useState<string>('');

  useEffect(() => {
    loadData();
  }, []);

  const loadData = async () => {
    try {
      const response = await videoScriptService.list();
      setScripts(Array.isArray(response) ? response : (response as any).data || []);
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

  const getProgress = (s: VideoScript) => {
    const baseTotal = 4;
    let baseDone = 0;
    if (s.scriptSetting && s.scriptSetting.trim()) baseDone += 1;
    if (s.outline && s.outline.trim()) baseDone += 1;
    if (s.hooksJson && s.hooksJson.trim()) baseDone += 1;
    if (s.prologue && s.prologue.trim()) baseDone += 1;

    const epCount = s.episodeCount ?? 0;
    const epDone = Math.min(s.currentEpisode ?? 0, epCount);

    const total = baseTotal + (epCount > 0 ? epCount : 0);
    const done = baseDone + epDone;
    return total > 0 ? Math.round((done / total) * 100) : 0;
  };

  const modeLabel = (mode?: string) => {
    if (mode === 'PURE_NARRATION') return '纯解说';
    if (mode === 'HALF_NARRATION') return '半解说';
    return mode || '';
  };

  const formatLabel = (fmt?: string) => {
    if (fmt === 'SCENE') return '集-场台本';
    if (fmt === 'STORYBOARD') return '分镜脚本';
    if (fmt === 'NARRATION') return '解说口播';
    return fmt || '';
  };

  const filteredScripts = useMemo(() => {
    const kw = keyword.trim().toLowerCase();
    return scripts.filter((item) => {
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
  }, [activeFilter, keyword, scripts]);

  return (
    <div className="factory-list-page">
      <div className="factory-header">
        <div className="factory-header-top">
          <div>
            <h1 className="factory-title">
              <span className="factory-title-icon-wrap">
                <FilmIcon className="factory-title-svg" />
              </span>
              <span>剧本工厂</span>
              <span className="factory-count-badge">{scripts.length}</span>
            </h1>
            <p className="factory-subtitle">管理短剧与解说系列脚本，从设定、看点到分集台本全程同步。</p>
          </div>
          <Button
            type="primary"
            icon={<PlusOutlined />}
            className="factory-create-btn"
            onClick={() => navigate('/video-scripts/create')}
          >
            新建系列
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
            placeholder="搜索剧本名称或创意..."
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            className="factory-search-input"
          />
        </div>
      </div>

      {loading ? (
        <div className="factory-state-box">
          <Spin size="large" tip="正在加载剧本系列..." />
        </div>
      ) : filteredScripts.length === 0 ? (
        <div className="factory-state-box">
          <div className="factory-empty-icon">
            <FilmIcon />
          </div>
          <h3>{scripts.length === 0 ? '还没有剧本系列' : '没有符合条件的剧本系列'}</h3>
          <p>
            {scripts.length === 0
              ? '创建你的第一个短视频或短剧系列，自动拆分集数与镜头台本。'
              : '切换筛选状态或清空搜索关键词试试。'}
          </p>
          <Button
            type="primary"
            icon={<PlusOutlined />}
            className="factory-create-btn"
            onClick={() => navigate('/video-scripts/create')}
          >
            新建系列
          </Button>
        </div>
      ) : (
        <div className="script-grid">
          {filteredScripts.map((item) => {
            const percent = getProgress(item);
            const modeText = modeLabel(item.mode);
            const fmtText = formatLabel(item.scriptFormat);
            const epTotal = item.episodeCount || 0;
            const epCur = item.currentEpisode || 0;

            return (
              <article
                key={item.id}
                className="script-card"
                onClick={() => navigate(`/video-scripts/${item.id}`)}
              >
                <div className="script-slate-badge">
                  <span className="script-slate-episodes">{epTotal}</span>
                  <span className="script-slate-unit">集系列</span>
                  {item.targetSeconds ? (
                    <span className="script-slate-duration">{item.targetSeconds}s</span>
                  ) : null}
                </div>

                <div className="script-card-main">
                  <div className="script-card-top">
                    <h3 className="script-card-title">{item.title}</h3>
                    {renderStatusPill(item.status)}
                  </div>

                  <p className="script-card-idea">{item.idea || '暂无剧本创意描述'}</p>

                  <div className="script-specs-line">
                    {modeText && <span className="script-spec-item">{modeText}</span>}
                    {fmtText && <span className="script-spec-item">{fmtText}</span>}
                    <span className="script-spec-item">{item.sceneCount || 0} 镜头/集</span>
                    <span className="script-spec-item">已完成 {epCur}/{epTotal} 集</span>
                  </div>

                  <div className="script-progress-row">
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
                    <span className="script-progress-pct">{percent}%</span>
                  </div>

                  <div className="script-card-footer">
                    <span className="factory-card-time">
                      更新于 {dayjs(item.updatedAt).format('MM-DD HH:mm')}
                    </span>
                    <span className="factory-enter-link">
                      进入脚本台 <ArrowRightIcon className="factory-enter-arrow" />
                    </span>
                  </div>
                </div>
              </article>
            );
          })}
        </div>
      )}
    </div>
  );
};

export default VideoScriptListPage;
