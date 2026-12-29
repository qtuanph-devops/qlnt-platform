import {
  Modal,
  ModalOverlay,
  ModalContent,
  ModalHeader,
  ModalBody,
  ModalFooter,
  ModalCloseButton,
  Button,
  VStack,
  HStack,
  Box,
  Badge,
  Divider,
  Text,
  useColorModeValue,
} from '@chakra-ui/react';
import { formatBillType, formatCurrency, formatDate } from 'utils/formatters';

const PaymentModal = ({ isOpen, onClose, bill, onSubmit }) => {
  const textColor = useColorModeValue('secondaryGray.900', 'white');
  const subtleBg = useColorModeValue('gray.50', 'navy.700');

  if (!bill) {
    return null;
  }

  const handleConfirm = () => {
    if (onSubmit) {
      onSubmit({
        billId: bill.id,
        amount: bill.amount,
        paymentMethod: 'BANK_TRANSFER',
      });
    }
  };

  return (
    <Modal isOpen={isOpen} onClose={onClose} size="lg">
      <ModalOverlay />
      <ModalContent>
        <ModalHeader>
          <Text fontSize="lg" fontWeight="700" color={textColor}>
            Thanh toán hóa đơn #{bill.id}
          </Text>
        </ModalHeader>
        <ModalCloseButton />
        <ModalBody>
          <VStack align="stretch" spacing={3}>
            <Box p={4} borderRadius="md" bg={subtleBg}>
              <VStack align="stretch" spacing={2}>
                <HStack justify="space-between">
                  <Text color="gray.500" fontSize="sm">Căn hộ</Text>
                  <Text fontWeight="700" color={textColor}>{bill.apartmentNumber || '-'}</Text>
                </HStack>
                <HStack justify="space-between">
                  <Text color="gray.500" fontSize="sm">Loại hóa đơn</Text>
                  <Text fontWeight="600" color={textColor}>{formatBillType(bill.billType)}</Text>
                </HStack>
                <HStack justify="space-between">
                  <Text color="gray.500" fontSize="sm">Số tiền</Text>
                  <Text fontWeight="700" fontSize="lg" color="green.500">
                    {formatCurrency(bill.amount)}
                  </Text>
                </HStack>
                <HStack justify="space-between">
                  <Text color="gray.500" fontSize="sm">Hạn thanh toán</Text>
                  <Text fontWeight="600" color={textColor}>{formatDate(bill.dueDate)}</Text>
                </HStack>
                <HStack justify="space-between">
                  <Text color="gray.500" fontSize="sm">Trạng thái</Text>
                  <Badge colorScheme={bill.status === 'PAID' ? 'green' : 'orange'}>
                    {bill.status || 'UNPAID'}
                  </Badge>
                </HStack>
                {bill.paymentReferenceCode && (
                  <HStack justify="space-between">
                    <Text color="gray.500" fontSize="sm">Mã tham chiếu</Text>
                    <Text fontFamily="mono" fontWeight="700" color={textColor}>
                      {bill.paymentReferenceCode}
                    </Text>
                  </HStack>
                )}
                {bill.description && (
                  <>
                    <Divider />
                    <Text color="gray.500" fontSize="sm">Nội dung</Text>
                    <Text color={textColor} fontSize="sm">{bill.description}</Text>
                  </>
                )}
              </VStack>
            </Box>
            <Text fontSize="xs" color="gray.500">
              Hệ thống chưa tích hợp cổng thanh toán bên thứ 3. Vui lòng chuyển khoản thủ công theo mã tham chiếu trên và bấm xác nhận để ghi nhận giao dịch.
            </Text>
          </VStack>
        </ModalBody>
        <ModalFooter gap={2}>
          <Button variant="outline" fontSize="sm" borderRadius="10px" onClick={onClose}>
            Đóng
          </Button>
          {bill.status !== 'PAID' && onSubmit && (
            <Button
              colorScheme="green"
              fontSize="sm"
              fontWeight="600"
              borderRadius="10px"
              onClick={handleConfirm}
            >
              Xác nhận đã thanh toán
            </Button>
          )}
        </ModalFooter>
      </ModalContent>
    </Modal>
  );
};

export default PaymentModal;
