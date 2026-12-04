import React from 'react';
import { createPortal } from 'react-dom';
import { DownOutlined, StarFilled } from '@ant-design/icons';
import type { AIModel } from '@/services/creditService';
import { useAppleSelectDropdown, getAppleSelectDropdownPosition } from './useAppleSelectDropdown';

interface OutlineTemplateOption {
  id: number;
  name: string;
  description?: string;
  isDefault?: boolean;
}

interface OutlineTemplateSelectProps {
  value?: number;
  onChange: (value: number | undefined) => void;
  options: OutlineTemplateOption[];
  loading?: boolean;
  placeholder?: string;
  defaultOptionLabel?: string;
  showDefaultOption?: boolean;
}

export const OutlineTemplateSelect: React.FC<OutlineTemplateSelectProps> = ({
  value,
  onChange,
  options,
  loading,
  placeholder = '默认使用系统模板',
  defaultOptionLabel = '默认使用系统模板',
  showDefaultOption = true,
}) => {
  const { isOpen, setIsOpen, position, setPosition, triggerRef, dropdownRef } = useAppleSelectDropdown();

  const handleToggle = () => {
    if (!loading) {
      if (!isOpen) {
        setPosition(getAppleSelectDropdownPosition(triggerRef.current, dropdownRef.current));
      }
      setIsOpen(!isOpen);
    }
  };

  const selectedOption = options.find(o => o.id === value);

  return (
    <div className="apple-select">
      <div 
        ref={triggerRef}
        className={`apple-select-trigger ${isOpen ? 'open' : ''}`}
        onClick={handleToggle}
      >
        {selectedOption ? (
          <span className="apple-select-value">{selectedOption.name}</span>
        ) : (
          <span className="apple-select-placeholder">
            {loading ? '加载中...' : placeholder}
          </span>
        )}
        <DownOutlined className="apple-select-arrow" />
      </div>

      {isOpen && createPortal(
        <div 
          ref={dropdownRef}
          className="apple-select-dropdown-portal"
          style={{ 
            top: position.top, 
            left: position.left, 
            width: position.width,
            maxHeight: position.maxHeight,
            transformOrigin: position.placement === 'top' ? 'bottom center' : 'top center'
          }}
        >
          {showDefaultOption && <div
              className={`apple-select-option ${!value ? 'selected' : ''}`}
              onClick={() => {
                onChange(undefined);
                setIsOpen(false);
              }}
            >
               <span className="apple-select-option-name">{defaultOptionLabel}</span>
            </div>}
          {options.map((option) => (
            <div
              key={option.id}
              className={`apple-select-option ${value === option.id ? 'selected' : ''}`}
              onClick={() => {
                onChange(option.id);
                setIsOpen(false);
              }}
            >
              {option.isDefault && <StarFilled className="apple-select-option-star" />}
              <span className="apple-select-option-name">{option.name}</span>
              {option.description && (
                <span className="apple-select-option-desc">{option.description}</span>
              )}
            </div>
          ))}
        </div>,
        document.body
      )}
    </div>
  );
};

interface AIModelSelectProps {
  value?: string;
  onChange: (value: string) => void;
  options: AIModel[];
  loading?: boolean;
}

export const AIModelSelect: React.FC<AIModelSelectProps> = ({ value, onChange, options, loading }) => {
  const { isOpen, setIsOpen, position, setPosition, triggerRef, dropdownRef } = useAppleSelectDropdown();

  const handleToggle = () => {
    if (loading || options.length === 0) {
      return;
    }

    if (!isOpen) {
      setPosition(getAppleSelectDropdownPosition(triggerRef.current, dropdownRef.current));
    }

    setIsOpen(!isOpen);
  };

  const selectedOption = options.find((option) => String(option.id) === value);

  return (
    <div className="apple-select">
      <div
        ref={triggerRef}
        className={`apple-select-trigger ${isOpen ? 'open' : ''}`}
        onClick={handleToggle}
      >
        {selectedOption ? (
          <span className="apple-select-value">{selectedOption.displayName}</span>
        ) : (
          <span className="apple-select-placeholder">
            {loading ? '加载中...' : options.length > 0 ? '请选择模型' : '暂无可用模型'}
          </span>
        )}
        <DownOutlined className="apple-select-arrow" />
      </div>

      {isOpen && createPortal(
        <div
          ref={dropdownRef}
          className="apple-select-dropdown-portal"
          style={{
            top: position.top,
            left: position.left,
            width: position.width,
            maxHeight: position.maxHeight,
            transformOrigin: position.placement === 'top' ? 'bottom center' : 'top center'
          }}
        >
          {options.map((option) => (
            <div
              key={option.id}
              className={`apple-select-option ${value === String(option.id) ? 'selected' : ''}`}
              onClick={() => {
                onChange(String(option.id));
                setIsOpen(false);
              }}
            >
              {option.isDefault && <StarFilled className="apple-select-option-star" />}
              <span className="apple-select-option-name">{option.displayName}</span>
              {option.description && (
                <span className="apple-select-option-desc">
                  {option.description}
                </span>
              )}
            </div>
          ))}
        </div>,
        document.body
      )}
    </div>
  );
};

