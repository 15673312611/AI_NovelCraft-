import React, { useEffect, useState } from 'react';
import { useNavigate } from 'react-router-dom';
import { getAllGenerators, AiGenerator } from '../services/aiGeneratorService';
import './GeneratorListPage.css';
import GeneratorTaskModal from '@/components/generators/GeneratorTaskModal';
import type { GeneratorTask, WorkspaceSession } from '@/utils/generatorWorkspace';

const GeneratorListPage: React.FC = () => {
  const navigate = useNavigate();
  const [generators, setGenerators] = useState<AiGenerator[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [activeCategory, setActiveCategory] = useState<string>('all');
  const [selectedGenerator, setSelectedGenerator] = useState<AiGenerator | null>(null);
  const [modalTab, setModalTab] = useState<'create' | 'history'>('create');

  useEffect(() => {
    loadGenerators();
  }, []);

  const loadGenerators = async () => {
    try {
      setLoading(true);
      setError(null);
      const data = await getAllGenerators();
      setGenerators(data);
    } catch (err: any) {
      console.error('工具加载失败:', err);
      setError(err.message || '暂时无法加载工具列表');
    } finally {
      setLoading(false);
    }
  };

  const handleGeneratorClick = (generator: AiGenerator) => {
    setModalTab('create');
    setSelectedGenerator(generator);
  };

  const submitTask = (task: GeneratorTask) => navigate(`/ai-chat?generatorId=${task.generatorId}&task=${task.id}`, { state: { task } });
  const openHistory = (session: WorkspaceSession) => navigate(`/ai-chat?sessionId=${encodeURIComponent(session.id)}`);

  const getVisual = (iconName: string, category: string) => {
    const iconMap: Record<string, { iconClass: string; decoClass: string }> = {
      document: { iconClass: 'fa-solid fa-book-atlas', decoClass: 'fa-solid fa-book' },
      'document-text': { iconClass: 'fa-solid fa-file-pen', decoClass: 'fa-solid fa-pen-nib' },
      'cursor-click': { iconClass: 'fa-solid fa-hand-pointer', decoClass: 'fa-solid fa-hand-sparkles' },
      'list-bullet': { iconClass: 'fa-solid fa-list-check', decoClass: 'fa-solid fa-sitemap' },
      rocket: { iconClass: 'fa-solid fa-rocket', decoClass: 'fa-solid fa-rocket' },
      user: { iconClass: 'fa-solid fa-user-astronaut', decoClass: 'fa-solid fa-users' },
      'light-bulb': { iconClass: 'fa-regular fa-lightbulb', decoClass: 'fa-solid fa-lightbulb' },
      'document-duplicate': { iconClass: 'fa-solid fa-file-lines', decoClass: 'fa-solid fa-align-left' },
      'chat-bubble': { iconClass: 'fa-solid fa-comment-dots', decoClass: 'fa-solid fa-robot' },
      image: { iconClass: 'fa-solid fa-wand-magic-sparkles', decoClass: 'fa-solid fa-image' },
      'list-ol': { iconClass: 'fa-solid fa-list-ol', decoClass: 'fa-solid fa-diagram-project' },
      tags: { iconClass: 'fa-solid fa-tags', decoClass: 'fa-solid fa-tag' },
      globe: { iconClass: 'fa-solid fa-globe', decoClass: 'fa-solid fa-earth-asia' },
      'table-cells': { iconClass: 'fa-solid fa-table-cells', decoClass: 'fa-solid fa-table-list' },
      'chart-line': { iconClass: 'fa-solid fa-chart-line', decoClass: 'fa-solid fa-arrow-trend-up' },
      crosshairs: { iconClass: 'fa-solid fa-crosshairs', decoClass: 'fa-solid fa-bullseye' },
      'magnifying-glass-chart': { iconClass: 'fa-solid fa-magnifying-glass-chart', decoClass: 'fa-solid fa-magnifying-glass' },
      'file-chart-column': { iconClass: 'fa-solid fa-file-circle-check', decoClass: 'fa-solid fa-chart-column' },
    };
    const toneMap: Record<string, string> = {
      document: 'purple',
      'document-text': 'orange',
      'cursor-click': 'pink',
      'list-bullet': 'blue',
      rocket: 'purple',
      user: 'pink',
      'light-bulb': 'orange',
      'document-duplicate': 'blue',
      'chat-bubble': 'slate',
      image: 'pink',
    };
    return {
      ...(iconMap[iconName] || { iconClass: 'fa-solid fa-comment-dots', decoClass: 'fa-solid fa-robot' }),
      tone: toneMap[iconName] || (category === 'general' ? 'slate' : 'purple'),
    };
  };

  const getCategoryLabel = (category: string): string => {
    const categoryMap: { [key: string]: string } = {
      'visual': '视觉',
      'planning': '规划',
      'writing': '写作',
      'character': '角色',
      'general': '通用',
    };
    return categoryMap[category] || category;
  };

  const WorkshopHeader = () => (
    <div className="workshop-header">
      <div style={{ display: 'flex', justifyContent: 'space-between', alignItems: 'flex-start', flexWrap: 'wrap', gap: 16 }}>
        <div>
          <h1 className="workshop-title">
            <i className="workshop-magic-icon fa-solid fa-hat-wizard" aria-hidden="true" />
            AI写作工坊
          </h1>
          <p className="workshop-subtitle">选择工具，填写需求，生成结果后继续打磨。</p>
        </div>

        <div className="workshop-quick-actions">
        <button type="button" className="workshop-history-link" onClick={() => navigate('/ai-chat')}><i className="fa-solid fa-clock-rotate-left" /> 创作记录</button>
        <button
          type="button"
          onClick={() => navigate('/cover-generator')}
          style={{
            display: 'inline-flex',
            alignItems: 'center',
            gap: 8,
            padding: '10px 20px',
            background: 'linear-gradient(135deg, #6366f1 0%, #a855f7 50%, #ec4899 100%)',
            color: '#ffffff',
            border: 'none',
            borderRadius: '14px',
            cursor: 'pointer',
            fontWeight: 700,
            fontSize: '14px',
            boxShadow: '0 8px 20px rgba(168, 85, 247, 0.35)',
            transition: 'all 0.3s ease',
          }}
          onMouseOver={(e) => {
            e.currentTarget.style.transform = 'translateY(-2px)';
            e.currentTarget.style.boxShadow = '0 12px 26px rgba(168, 85, 247, 0.45)';
          }}
          onMouseOut={(e) => {
            e.currentTarget.style.transform = 'translateY(0)';
            e.currentTarget.style.boxShadow = '0 8px 20px rgba(168, 85, 247, 0.35)';
          }}
        >
          <i className="fa-solid fa-wand-magic-sparkles" />
          <span>小说封面工坊</span>
        </button>
        </div>
      </div>

      {/* 分类过滤 */}
      <div style={{ display: 'flex', gap: 8, marginTop: 24, flexWrap: 'wrap' }}>
        {[
          { key: 'all', label: '全部工具' },
          { key: 'visual', label: '🎨 视觉封面' },
          { key: 'planning', label: '📖 剧情规划' },
          { key: 'writing', label: '✍️ 正文写作' },
          { key: 'character', label: '🎭 角色塑造' },
          { key: 'general', label: '💡 通用灵感' },
        ].map((tab) => (
          <button
            key={tab.key}
            type="button"
            onClick={() => setActiveCategory(tab.key)}
            style={{
              padding: '6px 16px',
              borderRadius: '20px',
              border: '1px solid',
              borderColor: activeCategory === tab.key ? '#7c3aed' : '#e2e8f0',
              background: activeCategory === tab.key ? 'linear-gradient(135deg, rgba(99, 102, 241, 0.12) 0%, rgba(168, 85, 247, 0.15) 100%)' : '#ffffff',
              color: activeCategory === tab.key ? '#7c3aed' : '#64748b',
              fontWeight: activeCategory === tab.key ? 700 : 500,
              fontSize: '13px',
              cursor: 'pointer',
              transition: 'all 0.2s ease',
            }}
          >
            {tab.label}
          </button>
        ))}
      </div>
    </div>
  );

  if (loading) {
    return (
      <div className="generator-list-page">
        <div className="generator-container">
          <WorkshopHeader />
          <div className="loading-container">
            <div style={{ fontSize: '24px', marginBottom: '16px' }}>✨</div>
            <div>正在加载工坊工具...</div>
          </div>
        </div>
      </div>
    );
  }

  if (error) {
    return (
      <div className="generator-list-page">
        <div className="generator-container">
          <WorkshopHeader />
          <div className="error-container">
            <div style={{ fontSize: '48px', marginBottom: '20px' }}>😔</div>
            <h3>加载失败</h3>
            <p>{error}</p>
            <button 
              onClick={loadGenerators}
              style={{
                marginTop: '24px',
                padding: '12px 32px',
                background: 'linear-gradient(135deg, #667eea 0%, #764ba2 100%)',
                color: 'white',
                border: 'none',
                borderRadius: '12px',
                cursor: 'pointer',
                fontWeight: '500',
                fontSize: '15px',
              }}
            >
              重新加载
            </button>
          </div>
        </div>
      </div>
    );
  }

  const filteredGenerators = generators.filter((g) => {
    if (activeCategory === 'all') return true;
    return g.category === activeCategory;
  });

  const showCoverCard = activeCategory === 'all' || activeCategory === 'visual';
  const showTraceCard = activeCategory === 'all' || activeCategory === 'writing';

  return (
    <div className="generator-list-page">
      <div className="generator-container">
        <WorkshopHeader />

        <div className="generator-grid">
          {/* 置顶专属卡片：小说封面生成 */}
          {showCoverCard && (
            <button
              type="button"
              className="generator-card"
              onClick={() => navigate('/cover-generator')}
              style={{
                background: 'linear-gradient(135deg, rgba(255, 255, 255, 0.95) 0%, rgba(253, 244, 255, 0.9) 100%)',
                border: '1.5px solid rgba(217, 70, 239, 0.35)',
                boxShadow: '0 8px 24px rgba(217, 70, 239, 0.12)',
              }}
            >
              <i className="generator-card-deco fa-solid fa-wand-magic-sparkles" aria-hidden="true" />
              <span className="generator-card-header">
                <span
                  className="generator-icon"
                  style={{
                    background: 'linear-gradient(135deg, #ec4899 0%, #a855f7 50%, #6366f1 100%)',
                    boxShadow: '0 6px 16px rgba(236, 72, 153, 0.35)',
                  }}
                >
                  <i className="fa-solid fa-paintbrush" aria-hidden="true" />
                </span>
                <span
                  style={{
                    background: 'linear-gradient(135deg, #ec4899 0%, #a855f7 100%)',
                    color: '#ffffff',
                    fontSize: '11px',
                    fontWeight: 800,
                    padding: '2px 8px',
                    borderRadius: '6px',
                    textTransform: 'uppercase',
                    letterSpacing: '0.5px',
                  }}
                >
                  NEW 热门
                </span>
              </span>
              <span className="generator-content">
                <strong style={{ color: '#9333ea' }}>小说封面生成</strong>
                <span>输入小说名称与简介，一键批量生成商业级精美小说封面，支持多风格与多模型</span>
              </span>
              <span className="generator-card-footer">
                <span
                  className="generator-category-badge"
                  style={{ background: '#fdf4ff', color: '#d946ef', fontWeight: 700 }}
                >
                  视觉设计
                </span>
              </span>
            </button>
          )}

          {showTraceCard && (
            <button
              type="button"
              className="generator-card generator-trace-card"
              onClick={() => navigate('/ai-generators/trace-removal')}
            >
              <i className="generator-card-deco fa-solid fa-eraser" aria-hidden="true" />
              <span className="generator-card-header">
                <span className="generator-icon">
                  <i className="fa-solid fa-wand-magic-sparkles" aria-hidden="true" />
                </span>
                <span className="generator-trace-card-badge">正文处理</span>
              </span>
              <span className="generator-content">
                <strong>小说 AI 消痕</strong>
                <span>深度改写小说正文，保留人物、设定和事件顺序，让文字读起来更自然。</span>
              </span>
              <span className="generator-card-footer">
                <span className="generator-category-badge writing">强力消痕</span>
                <span className="generator-trace-card-arrow">开始使用 <i className="fa-solid fa-arrow-right" /></span>
              </span>
            </button>
          )}

          {filteredGenerators.map((generator) => {
            const visual = getVisual(generator.icon, generator.category);
            return (
              <article
                key={generator.id}
                className="generator-card generator-tool-card"
              >
                <button type="button" className="generator-tool-main" onClick={() => handleGeneratorClick(generator)}>
                <i className={`generator-card-deco ${visual.decoClass}`} aria-hidden="true" />
                <span className="generator-card-header">
                  <span className={`generator-icon tone-${visual.tone}`}>
                    <i className={visual.iconClass} aria-hidden="true" />
                  </span>
                </span>
                <span className="generator-content">
                  <strong>{generator.name}</strong>
                  <span>{generator.description}</span>
                </span>
                </button>
                <span className="generator-card-footer">
                  <span className={`generator-category-badge ${generator.category}`}>
                    {getCategoryLabel(generator.category)}
                  </span>
                  <span className="generator-tool-actions"><button type="button" onClick={() => { setModalTab('history'); setSelectedGenerator(generator); }}>历史结果</button><button type="button" onClick={() => handleGeneratorClick(generator)}>开始创作 <i className="fa-solid fa-arrow-right" /></button></span>
                </span>
              </article>
            );
          })}
        </div>
      </div>
      <GeneratorTaskModal open={Boolean(selectedGenerator)} generator={selectedGenerator} initialTab={modalTab} onCancel={() => setSelectedGenerator(null)} onSubmit={submitTask} onOpenHistory={openHistory} />
    </div>
  );
};

export default GeneratorListPage;
