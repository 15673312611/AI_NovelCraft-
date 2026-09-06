import { type FC, type ReactNode } from 'react'
import { Breadcrumb, Space, Typography } from 'antd'
import { HomeOutlined } from '@ant-design/icons'
import { Link } from 'react-router-dom'
import { motion } from 'framer-motion'
import styled from '@emotion/styled'
import { designTokens } from '@/theme'

const { Title, Text } = Typography

interface BreadcrumbItem {
  title: string
  path?: string
}

interface PageContainerProps {
  title: string
  description?: string
  icon?: ReactNode
  extra?: ReactNode
  breadcrumb?: BreadcrumbItem[]
  children: ReactNode
}

const Wrapper = styled.div`
  display: grid;
  gap: 28px;
`

const HeroGrid = styled.div`
  display: grid;
  gap: 20px;
  grid-template-columns: minmax(0, 1.15fr) minmax(280px, 0.85fr);

  @media (max-width: 1120px) {
    grid-template-columns: 1fr;
  }
`

const IntroPanel = styled.div`
  position: relative;
  overflow: hidden;
  padding: 30px 32px;
  border: 1px solid rgba(221, 229, 239, 0.95);
  border-radius: 28px;
  background:
    radial-gradient(circle at top right, rgba(37, 99, 235, 0.12), transparent 26%),
    linear-gradient(135deg, rgba(255, 255, 255, 0.98) 0%, rgba(247, 250, 253, 0.96) 58%, rgba(241, 246, 252, 0.94) 100%);
  box-shadow:
    0 1px 0 rgba(255, 255, 255, 0.92) inset,
    0 22px 40px rgba(15, 23, 42, 0.06);

  &::after {
    content: '';
    position: absolute;
    inset: auto -40px -42px auto;
    width: 180px;
    height: 180px;
    border-radius: 50%;
    background: radial-gradient(circle, rgba(37, 99, 235, 0.08), transparent 70%);
    pointer-events: none;
  }

  @media (max-width: 768px) {
    padding: 24px 22px;
    border-radius: 24px;
  }
`

const IntroTop = styled.div`
  position: relative;
  z-index: 1;
  display: flex;
  align-items: flex-start;
  gap: 18px;
`

const IconShell = styled.div`
  width: 54px;
  height: 54px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border-radius: 18px;
  background:
    linear-gradient(180deg, rgba(255, 255, 255, 0.88), rgba(255, 255, 255, 0.2)),
    #eff6ff;
  color: ${designTokens.colors.primary};
  font-size: 22px;
  box-shadow:
    inset 0 1px 0 rgba(255, 255, 255, 0.92),
    0 14px 28px rgba(37, 99, 235, 0.12);
  flex-shrink: 0;
`

const IntroCopy = styled.div`
  display: grid;
  gap: 8px;
  min-width: 0;
`

const Eyebrow = styled.span`
  display: inline-flex;
  align-items: center;
  width: fit-content;
  padding: 6px 12px;
  border-radius: 999px;
  background: rgba(37, 99, 235, 0.08);
  color: ${designTokens.colors.primary};
  font-size: 11px;
  font-weight: 700;
  letter-spacing: 0.12em;
  text-transform: uppercase;
`

const IntroDescription = styled(Text)`
  max-width: 820px;
  color: ${designTokens.text.secondary};
  font-size: 15px;
  line-height: 1.8;
`

const AsidePanel = styled.div`
  display: grid;
  gap: 18px;
  align-content: start;
  padding: 24px;
  border: 1px solid rgba(223, 230, 238, 0.96);
  border-radius: 28px;
  background:
    linear-gradient(180deg, rgba(255, 255, 255, 0.96) 0%, rgba(249, 251, 253, 0.94) 100%);
  box-shadow:
    0 1px 0 rgba(255, 255, 255, 0.92) inset,
    0 18px 34px rgba(15, 23, 42, 0.04);

  @media (max-width: 768px) {
    padding: 20px;
    border-radius: 24px;
  }
`

const MetaBlock = styled.div`
  display: grid;
  gap: 10px;
  padding-bottom: 18px;
  border-bottom: 1px solid ${designTokens.surfaces.borderSubtle};

  &:last-of-type {
    padding-bottom: 0;
    border-bottom: none;
  }
`

const MetaLabel = styled(Text)`
  color: ${designTokens.text.quaternary};
  font-size: 11px;
  font-weight: 700;
  letter-spacing: 0.12em;
  text-transform: uppercase;
`

const ActionWrap = styled.div`
  display: flex;
  align-items: center;
  justify-content: flex-start;
  flex-wrap: wrap;
  gap: 12px;
`

const ContentStage = styled.div`
  display: grid;
  gap: 24px;
`

const ContentStack = styled(Space)`
  width: 100%;
`

const PageContainer: FC<PageContainerProps> = ({
  title,
  description,
  icon,
  extra,
  breadcrumb,
  children,
}) => {
  const breadcrumbItems = breadcrumb?.map((item, index) => ({
    key: `${item.title}-${index}`,
    title: item.path ? (
      <Link to={item.path} style={{ color: designTokens.text.tertiary }}>
        {item.title}
      </Link>
    ) : (
      <span style={{ color: designTokens.text.secondary }}>{item.title}</span>
    ),
  }))

  const pageLabel = breadcrumb?.[breadcrumb.length - 1]?.title ?? title

  return (
    <Wrapper>
      <motion.div initial={{ opacity: 0, y: 10 }} animate={{ opacity: 1, y: 0 }} transition={{ duration: 0.24 }}>
        <HeroGrid>
          <IntroPanel>
            <IntroTop>
              {icon && <IconShell>{icon}</IconShell>}
              <IntroCopy>
                <Eyebrow>管理工作区</Eyebrow>
                <Title level={2} style={{ margin: 0, color: designTokens.text.primary, fontSize: 34, lineHeight: 1.1 }}>
                  {title}
                </Title>
                {description && <IntroDescription>{description}</IntroDescription>}
              </IntroCopy>
            </IntroTop>
          </IntroPanel>

          <AsidePanel>
            <MetaBlock>
              <MetaLabel>页面定位</MetaLabel>
              <Text style={{ color: designTokens.text.primary, fontSize: 16, fontWeight: 700 }}>{pageLabel}</Text>
              <Breadcrumb
                items={[
                  {
                    key: 'home',
                    title: (
                      <Link to="/dashboard" style={{ color: designTokens.text.tertiary }}>
                        <HomeOutlined />
                      </Link>
                    ),
                  },
                  ...(breadcrumbItems ?? []),
                ]}
              />
            </MetaBlock>

            <MetaBlock>
              <MetaLabel>页面操作</MetaLabel>
              {extra ? (
                <ActionWrap>
                  <Space size={12} wrap>
                    {extra}
                  </Space>
                </ActionWrap>
              ) : (
                <Text style={{ color: designTokens.text.tertiary, lineHeight: 1.7 }}>
                  当前页采用新的内容工作台布局，左侧导航保持不变，主内容区以更清晰的模块比例组织信息。
                </Text>
              )}
            </MetaBlock>
          </AsidePanel>
        </HeroGrid>
      </motion.div>

      <ContentStage>
        <motion.div initial={{ opacity: 0, y: 14 }} animate={{ opacity: 1, y: 0 }} transition={{ duration: 0.28, delay: 0.04 }}>
          <ContentStack direction="vertical" size={24}>
            {children}
          </ContentStack>
        </motion.div>
      </ContentStage>
    </Wrapper>
  )
}

export default PageContainer
